#ifndef __STDC_CONSTANT_MACROS
#define __STDC_CONSTANT_MACROS
#endif

#include "decoder.h"

#include <algorithm>
#include <cerrno>
#include <cmath>
#include <cstdint>
#include <limits>
#include <stdexcept>
#include <string>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/buffer.h>
#include <libavutil/error.h>
#include <libavutil/frame.h>
#include <libavutil/hwcontext.h>
#include <libavutil/hwcontext_d3d11va.h>
#include <libavutil/pixdesc.h>
#include <libavutil/pixfmt.h>
}

namespace windowrec {
namespace {

constexpr double kSeekForwardMaxSec = 0.5;
constexpr double kClipStartTailToleranceSec = 0.5;

std::string AvErrorText(int code) {
    char buf[AV_ERROR_MAX_STRING_SIZE] = {0};
    av_strerror(code, buf, sizeof(buf));
    return std::string(buf) + " (" + std::to_string(code) + ")";
}

void Check(int ret, const char* ctx) {
    if (ret < 0) throw std::runtime_error(std::string(ctx) + ": " + AvErrorText(ret));
}

void AllowD3d11vaH264Baseline(AVCodecContext* dctx) {
    if (dctx->profile == AV_PROFILE_H264_BASELINE) {
        dctx->hwaccel_flags |= AV_HWACCEL_FLAG_ALLOW_PROFILE_MISMATCH;
    }
}

bool D3d11vaForCodec(AVCodecID codecId) {
    return codecId == AV_CODEC_ID_H264;
}

bool D3d11vaForStream(AVCodecID codecId, int format) {
    return D3d11vaForCodec(codecId) &&
           (format == AV_PIX_FMT_NONE || format == AV_PIX_FMT_YUV420P ||
            format == AV_PIX_FMT_YUVJ420P);
}

AVPixelFormat GetHwFormat(AVCodecContext* ctx, const AVPixelFormat* fmts) {
    AVPixelFormat software = AV_PIX_FMT_NONE;
    for (const AVPixelFormat* fmt = fmts; *fmt != AV_PIX_FMT_NONE; ++fmt) {
        if (*fmt == AV_PIX_FMT_D3D11) {
            // Manual frames-context: forces BindFlags (otherwise FFmpeg sets only
            // BIND_DECODER and the surfaces are not sampleable).
            AVBufferRef* frames = av_hwframe_ctx_alloc(ctx->hw_device_ctx);
            if (!frames) return AV_PIX_FMT_NONE;
            auto* fc = reinterpret_cast<AVHWFramesContext*>(frames->data);
            fc->format = AV_PIX_FMT_D3D11;
            fc->sw_format = AV_PIX_FMT_NV12;
            fc->width = ctx->coded_width;
            fc->height = ctx->coded_height;
            fc->initial_pool_size = 32; // DPB H.264 refs + frames in flight
            auto* d3dfc = reinterpret_cast<AVD3D11VAFramesContext*>(fc->hwctx);
            d3dfc->BindFlags = D3D11_BIND_DECODER | D3D11_BIND_SHADER_RESOURCE;
            if (av_hwframe_ctx_init(frames) < 0) {
                av_buffer_unref(&frames);
                return AV_PIX_FMT_NONE;
            }
            ctx->hw_frames_ctx = frames;
            return AV_PIX_FMT_D3D11;
        }
        const AVPixFmtDescriptor* desc = av_pix_fmt_desc_get(*fmt);
        if (software == AV_PIX_FMT_NONE && desc && (desc->flags & AV_PIX_FMT_FLAG_HWACCEL) == 0) {
            software = *fmt;
        }
    }
    // No D3D11 surface for this stream (High 10, 4:2:2, 4:4:4 whose format was
    // unknown at open): decode in software; Present() routes to CpuFrames.
    return software;
}

// Attaches the compositor device as a D3D11VA hwdevice context and returns the
// owned AVBufferRef; dctx gets its own reference and the get_format callback.
AVBufferRef* AttachD3d11va(AVCodecContext* dctx, const Gpu& gpu) {
    AVBufferRef* hwdev = av_hwdevice_ctx_alloc(AV_HWDEVICE_TYPE_D3D11VA);
    if (!hwdev) throw std::runtime_error("av_hwdevice_ctx_alloc");
    auto* hwdc = reinterpret_cast<AVHWDeviceContext*>(hwdev->data);
    auto* d3dctx = reinterpret_cast<AVD3D11VADeviceContext*>(hwdc->hwctx);
    // Hand FFmpeg one AddRef'd device reference (clone + forget in the Rust port).
    gpu.device->AddRef();
    d3dctx->device = gpu.device.Get();
    const int init = av_hwdevice_ctx_init(hwdev);
    if (init < 0) {
        av_buffer_unref(&hwdev);
        Check(init, "hwdevice_ctx_init");
    }
    AVBufferRef* dctxHwdev = av_buffer_ref(hwdev);
    if (!dctxHwdev) {
        av_buffer_unref(&hwdev);
        throw std::runtime_error("av_buffer_ref(hw_device_ctx)");
    }
    dctx->hw_device_ctx = dctxHwdev;
    dctx->get_format = GetHwFormat;
    return hwdev;
}

// Owns FFmpeg resources allocated while Decoder::Open is still fallible.
struct OpenResources {
    AVFormatContext* fmt = nullptr;
    AVCodecContext* dctx = nullptr;
    AVBufferRef* hwdev = nullptr;

    ~OpenResources() {
        if (dctx) avcodec_free_context(&dctx);
        if (hwdev) av_buffer_unref(&hwdev);
        if (fmt) avformat_close_input(&fmt);
    }
};

std::optional<double> CoverContainerDuration(std::optional<double> streamSec, int64_t containerUs) {
    std::optional<double> containerSec;
    if (containerUs > 0) {
        const double s = static_cast<double>(containerUs) / 1000000.0;
        if (std::isfinite(s) && s > 0.0) containerSec = s;
    }
    if (streamSec && containerSec) return std::max(*streamSec, *containerSec);
    return streamSec ? streamSec : containerSec;
}

} // namespace

OwnedFrame::~OwnedFrame() {
    if (frame_) av_frame_free(&frame_);
}

OwnedFrame::OwnedFrame(OwnedFrame&& other) noexcept : frame_(other.frame_) {
    other.frame_ = nullptr;
}

OwnedFrame& OwnedFrame::operator=(OwnedFrame&& other) noexcept {
    if (this != &other) {
        if (frame_) av_frame_free(&frame_);
        frame_ = other.frame_;
        other.frame_ = nullptr;
    }
    return *this;
}

OwnedFrame DecodeFrameN(const std::string& path, const Gpu& gpu, uint32_t n) {
    OpenResources res;
    Check(avformat_open_input(&res.fmt, path.c_str(), nullptr, nullptr), "open_input");
    Check(avformat_find_stream_info(res.fmt, nullptr), "find_stream_info");
    const int vidx = av_find_best_stream(res.fmt, AVMEDIA_TYPE_VIDEO, -1, -1, nullptr, 0);
    if (vidx < 0) throw std::runtime_error("no video stream in " + path);
    AVStream* stream = res.fmt->streams[vidx];
    if (!stream || !stream->codecpar) throw std::runtime_error("codecpar null");
    AVCodecParameters* codecpar = stream->codecpar;
    if (!D3d11vaForCodec(codecpar->codec_id)) {
        throw std::runtime_error("decode_frame_n only supports H.264 D3D11VA (codec_id " +
                                 std::to_string(static_cast<int>(codecpar->codec_id)) + ")");
    }
    const AVCodec* dec = avcodec_find_decoder(codecpar->codec_id);
    if (!dec) throw std::runtime_error("no decoder for H.264");
    res.dctx = avcodec_alloc_context3(dec);
    if (!res.dctx) throw std::runtime_error("avcodec_alloc_context3");
    Check(avcodec_parameters_to_context(res.dctx, codecpar), "params_to_ctx");
    AllowD3d11vaH264Baseline(res.dctx);
    res.hwdev = AttachD3d11va(res.dctx, gpu);
    Check(avcodec_open2(res.dctx, dec, nullptr), "avcodec_open2");

    struct Local {
        AVPacket* pkt = nullptr;
        AVFrame* frame = nullptr;
        ~Local() {
            if (frame) av_frame_free(&frame);
            if (pkt) av_packet_free(&pkt);
        }
    } local;
    local.pkt = av_packet_alloc();
    local.frame = av_frame_alloc();
    if (!local.pkt) throw std::runtime_error("av_packet_alloc");
    if (!local.frame) throw std::runtime_error("av_frame_alloc");

    uint32_t got = 0;
    bool finished = false;
    while (!finished) {
        const int read = av_read_frame(res.fmt, local.pkt);
        if (read == AVERROR_EOF) {
            Check(avcodec_send_packet(res.dctx, nullptr), "send_eof");
        } else {
            Check(read, "read_frame");
            if (local.pkt->stream_index != vidx) {
                av_packet_unref(local.pkt);
                continue;
            }
            Check(avcodec_send_packet(res.dctx, local.pkt), "send_packet");
            av_packet_unref(local.pkt);
        }
        while (true) {
            const int r = avcodec_receive_frame(res.dctx, local.frame);
            if (r == AVERROR(EAGAIN) || r == AVERROR_EOF) {
                if (r == AVERROR_EOF) finished = true;
                break;
            }
            Check(r, "receive_frame");
            if (got == n) {
                // Callers hand this to the compositor, which reads a D3D11 texture;
                // get_hw_format's software fallback has none.
                if (local.frame->format != AV_PIX_FMT_D3D11) {
                    throw std::runtime_error(
                        "decode_frame_n: no D3D11 surface for this stream (format " +
                        std::to_string(local.frame->format) + ")");
                }
                AVFrame* clone = av_frame_clone(local.frame);
                if (!clone) throw std::runtime_error("av_frame_clone");
                return OwnedFrame(clone);
            }
            ++got;
        }
    }
    throw std::runtime_error("frame " + std::to_string(n) + " not found");
}

uint64_t ProbeFrameCount(const std::string& path) {
    AVFormatContext* fmt = nullptr;
    Check(avformat_open_input(&fmt, path.c_str(), nullptr, nullptr), "open_input");
    try {
        Check(avformat_find_stream_info(fmt, nullptr), "find_stream_info");
    } catch (...) {
        avformat_close_input(&fmt);
        throw;
    }
    const int vidx = av_find_best_stream(fmt, AVMEDIA_TYPE_VIDEO, -1, -1, nullptr, 0);
    uint64_t n = 0;
    if (vidx >= 0) {
        const AVStream* stream = fmt->streams[vidx];
        const int64_t nb = stream->nb_frames;
        if (nb > 0) {
            n = static_cast<uint64_t>(nb);
        } else {
            const AVRational afr = stream->avg_frame_rate;
            const int64_t dur = stream->duration;
            const AVRational tb = stream->time_base;
            if (afr.num != 0 && afr.den != 0 && dur > 0 && tb.den != 0) {
                const double secs = static_cast<double>(dur) * tb.num / tb.den;
                n = static_cast<uint64_t>(
                    std::llround(secs * static_cast<double>(afr.num) / afr.den));
            }
        }
    }
    avformat_close_input(&fmt);
    if (n == 0) n = 360;
    return n;
}

std::unique_ptr<Decoder> Decoder::Open(const std::string& path, const Gpu& gpu) {
    OpenResources res;
    Check(avformat_open_input(&res.fmt, path.c_str(), nullptr, nullptr), "open_input");
    Check(avformat_find_stream_info(res.fmt, nullptr), "find_stream_info");
    const int vidx = av_find_best_stream(res.fmt, AVMEDIA_TYPE_VIDEO, -1, -1, nullptr, 0);
    if (vidx < 0) throw std::runtime_error("no video stream in " + path);
    AVStream* stream = res.fmt->streams[vidx];
    if (!stream || !stream->codecpar) throw std::runtime_error("codecpar null");
    AVCodecParameters* codecpar = stream->codecpar;
    const AVCodecID codecId = codecpar->codec_id;
    const AVCodec* dec = avcodec_find_decoder(codecId);
    if (!dec) {
        throw std::runtime_error("no decoder for codec_id " + std::to_string(static_cast<int>(codecId)));
    }
    res.dctx = avcodec_alloc_context3(dec);
    if (!res.dctx) throw std::runtime_error("avcodec_alloc_context3");
    Check(avcodec_parameters_to_context(res.dctx, codecpar), "params_to_ctx");
    AllowD3d11vaH264Baseline(res.dctx);

    const int format = codecpar->format;
    const bool wantHw = gpu.backend != Backend::Cpu && D3d11vaForStream(codecId, format);
    std::unique_ptr<CpuFrames> cpu;
    if (!wantHw) {
        res.dctx->thread_count = 0;
        cpu = std::make_unique<CpuFrames>(gpu);
    } else if (format == AV_PIX_FMT_NONE) {
        // Unknown format may still turn out to have no D3D11 surface; get_hw_format
        // then falls back to software, and those frames need CpuFrames.
        cpu = std::make_unique<CpuFrames>(gpu);
    }
    if (wantHw) res.hwdev = AttachD3d11va(res.dctx, gpu);
    Check(avcodec_open2(res.dctx, dec, nullptr), "avcodec_open2");

    std::unique_ptr<Decoder> self(new Decoder());
    self->fmt_ = res.fmt;
    self->dctx_ = res.dctx;
    self->hwdev_ = res.hwdev;
    res.fmt = nullptr;
    res.dctx = nullptr;
    res.hwdev = nullptr;
    self->vidx_ = vidx;
    self->cpu_ = std::move(cpu);
    self->pkt_ = av_packet_alloc();
    self->frame_ = av_frame_alloc();
    self->peekFrame_ = av_frame_alloc();
    if (!self->pkt_) throw std::runtime_error("av_packet_alloc");
    if (!self->frame_) throw std::runtime_error("av_frame_alloc");
    if (!self->peekFrame_) throw std::runtime_error("av_frame_alloc (peek)");
    return self;
}

Decoder::~Decoder() {
    if (frame_) av_frame_free(&frame_);
    if (peekFrame_) av_frame_free(&peekFrame_);
    if (pkt_) av_packet_free(&pkt_);
    if (dctx_) avcodec_free_context(&dctx_);
    if (hwdev_) av_buffer_unref(&hwdev_);
    if (fmt_) avformat_close_input(&fmt_);
}

double Decoder::TbSec() const {
    const AVRational tb = fmt_->streams[vidx_]->time_base;
    return tb.den != 0 ? static_cast<double>(tb.num) / tb.den : 0.0;
}

AVFrame* Decoder::CurFrame() const {
    const bool hw = frame_->format == AV_PIX_FMT_D3D11;
    AVFrame* frame = frame_;
    if (cpu_ && !hw) frame = cpu_->Current();
    if (!frame || !frame->data[0]) return nullptr;
    return frame;
}

void Decoder::Rewind() {
    hasPeek_ = false;
    Check(av_seek_frame(fmt_, vidx_, 0, AVSEEK_FLAG_BACKWARD), "seek");
    avcodec_flush_buffers(dctx_);
    sentEof_ = false;
}

AVFrame* Decoder::SeekKeyframe(double seconds, double timebase) {
    const int64_t target = timebase > 0.0 ? static_cast<int64_t>(seconds / timebase) : 0;
    Check(av_seek_frame(fmt_, vidx_, target, AVSEEK_FLAG_BACKWARD), "seek_to");
    avcodec_flush_buffers(dctx_);
    hasPeek_ = false;
    hasCurPts_ = false;
    curPts_ = 0;
    sentEof_ = false;
    return Next();
}

AVFrame* Decoder::SeekTo(double seconds) {
    const double tbSec = TbSec();

    // Fast path: the current frame is the request, or forward decode within half
    // a GOP is cheaper than restarting from a keyframe.
    if (tbSec > 0.0 && hasCurPts_) {
        const double cur = static_cast<double>(curPts_) * tbSec;
        const double frameDur = 1.0 / std::max(Fps(), 1.0);
        if (cur <= seconds && seconds - cur < frameDur * 0.5) {
            return CurFrame();
        }
        if (cur < seconds && seconds - cur <= kSeekForwardMaxSec) {
            // Mirrors timeline_walk::decode_seek_forward: stop when the target has
            // been reached, or hold when a sparse gap is wider than the tail margin.
            while (true) {
                const NextFrameTime next = PeekNextTimeSec();
                const double currentSec = CurTimeSec();
                if (next.kind == NextFrameTime::Kind::At && currentSec <= seconds &&
                    seconds < next.seconds &&
                    next.seconds - currentSec > kClipStartTailToleranceSec) {
                    return CurFrame();
                }
                if (next.kind == NextFrameTime::Kind::Eof) return nullptr;
                AVFrame* frame = CommitPeek();
                if (!frame || !(next.kind == NextFrameTime::Kind::At &&
                                next.seconds < seconds - tbSec * 0.5)) {
                    return frame;
                }
            }
        }
    }

    // Indexed seek: demuxer may index a keyframe by DTS even when its PTS is
    // after the target; step back and forward-decode until the target frame.
    double back = 0.0;
    while (true) {
        const double from = std::max(seconds - back, 0.0);
        AVFrame* first = SeekKeyframe(from, tbSec);
        if (!first || tbSec <= 0.0 || first->best_effort_timestamp == INT64_MIN) return first;
        const double currentSec = CurTimeSec();
        if (currentSec < seconds - tbSec * 0.5) {
            while (true) {
                const NextFrameTime next = PeekNextTimeSec();
                const double cur = CurTimeSec();
                if (next.kind == NextFrameTime::Kind::At && cur <= seconds &&
                    seconds < next.seconds &&
                    next.seconds - cur > kClipStartTailToleranceSec) {
                    return CurFrame();
                }
                if (next.kind == NextFrameTime::Kind::Eof) return nullptr;
                AVFrame* frame = CommitPeek();
                if (!frame || !(next.kind == NextFrameTime::Kind::At &&
                                next.seconds < seconds - tbSec * 0.5)) {
                    return frame;
                }
            }
        }
        if (currentSec <= seconds || from == 0.0) return first;
        back = std::max(back * 2.0, kClipStartTailToleranceSec);
    }
}

AVFrame* Decoder::SeekToOrLast(double seconds) {
    AVFrame* frame = SeekTo(seconds);
    if (frame) return frame;
    // EOF emptied the current frame, but cur_pts still holds the last frame's
    // timestamp; left intact, SeekTo's fast path would take it.
    if (hasCurPts_) {
        const int64_t last = curPts_;
        hasCurPts_ = false;
        return SeekTo(static_cast<double>(last) * TbSec());
    }
    return frame;
}

double Decoder::CurTimeSec() const {
    const int64_t pts = frame_->best_effort_timestamp;
    return pts == INT64_MIN ? 0.0 : static_cast<double>(pts) * TbSec();
}

double Decoder::Fps() const {
    const AVRational r = fmt_->streams[vidx_]->avg_frame_rate;
    if (r.den != 0 && r.num != 0) return static_cast<double>(r.num) / r.den;
    return 30.0;
}

std::optional<double> Decoder::VideoStreamDurationSec() const {
    const AVStream* stream = fmt_->streams[vidx_];
    const int64_t duration = stream->duration;
    const double tbSec = TbSec();
    if (duration > 0 && tbSec > 0.0) {
        const double seconds = static_cast<double>(duration) * tbSec;
        if (std::isfinite(seconds) && seconds > 0.0) return seconds;
    }
    const int64_t nbFrames = stream->nb_frames;
    const double fps = Fps();
    if (nbFrames > 0 && std::isfinite(fps) && fps > 0.0) {
        return static_cast<double>(nbFrames) / fps;
    }
    return std::nullopt;
}

std::optional<double> Decoder::AvailableDurationSec() const {
    return CoverContainerDuration(VideoStreamDurationSec(), fmt_->duration);
}

bool Decoder::ReceiveInto(AVFrame* into) {
    while (true) {
        const int r = avcodec_receive_frame(dctx_, into);
        if (r == 0) return true;
        if (r == AVERROR_EOF) return false;
        if (r != AVERROR(EAGAIN)) Check(r, "receive_frame");
        if (sentEof_) return false;
        const int rr = av_read_frame(fmt_, pkt_);
        if (rr == AVERROR_EOF) {
            avcodec_send_packet(dctx_, nullptr);
            sentEof_ = true;
        } else {
            Check(rr, "read_frame");
            if (pkt_->stream_index == vidx_) {
                Check(avcodec_send_packet(dctx_, pkt_), "send_packet");
            }
            av_packet_unref(pkt_);
        }
    }
}

AVFrame* Decoder::Present() {
    if (frame_->format == AV_PIX_FMT_D3D11) return frame_;
    if (cpu_) return cpu_->Present(frame_);
    throw std::runtime_error("D3D11VA decoder returned a software frame without CpuFrames");
}

AVFrame* Decoder::Next() {
    if (hasPeek_) return CommitPeek();
    if (!ReceiveInto(frame_)) return nullptr;
    const int64_t pts = frame_->best_effort_timestamp;
    hasCurPts_ = pts != INT64_MIN;
    curPts_ = hasCurPts_ ? pts : 0;
    return Present();
}

NextFrameTime Decoder::PeekNextTimeSec() {
    if (!hasPeek_) {
        if (!ReceiveInto(peekFrame_)) return NextFrameTime::Eof();
        hasPeek_ = true;
    }
    const int64_t pts = peekFrame_->best_effort_timestamp;
    const double tbSec = TbSec();
    if (pts == INT64_MIN || tbSec <= 0.0) return NextFrameTime::Unknown();
    return NextFrameTime::At(static_cast<double>(pts) * tbSec);
}

AVFrame* Decoder::CommitPeek() {
    if (!hasPeek_) throw std::runtime_error("commit_peek without prior peek_next_time_sec");
    std::swap(frame_, peekFrame_);
    hasPeek_ = false;
    const int64_t pts = frame_->best_effort_timestamp;
    hasCurPts_ = pts != INT64_MIN;
    curPts_ = hasCurPts_ ? pts : 0;
    return Present();
}

} // namespace windowrec
