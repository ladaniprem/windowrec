#include "video_encoder.h"

#include <algorithm>
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <stdexcept>
#include <string>
#include <vector>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavutil/buffer.h>
#include <libavutil/error.h>
#include <libavutil/frame.h>
#include <libavutil/hwcontext.h>
#include <libavutil/hwcontext_d3d11va.h>
#include <libavutil/pixfmt.h>
}

#include "d3d_windows.h"

namespace windowrec {
namespace {

std::string AvErrorText(int code) {
    char buf[AV_ERROR_MAX_STRING_SIZE] = {0};
    av_strerror(code, buf, sizeof(buf));
    return std::string(buf) + " (" + std::to_string(code) + ")";
}

void Check(int ret, const char* ctx) {
    if (ret < 0) throw std::runtime_error(std::string(ctx) + ": " + AvErrorText(ret));
}

void TagExportColor(AVCodecContext* ctx, AVColorSpace matrix) {
    ctx->color_primaries = AVCOL_PRI_BT709;
    ctx->color_trc = AVCOL_TRC_BT709;
    ctx->colorspace = matrix;
    ctx->color_range = AVCOL_RANGE_MPEG;
}

// Frame system buffer allocated once and reused for every send.
AVFrame* AllocSwFrame(AVPixelFormat pixFmt, int width, int height) {
    AVFrame* frame = av_frame_alloc();
    if (!frame) throw std::runtime_error("av_frame_alloc (encoder buffer)");
    frame->format = pixFmt;
    frame->width = width;
    frame->height = height;
    const int ret = av_frame_get_buffer(frame, 0);
    if (ret < 0) {
        av_frame_free(&frame);
        Check(ret, "av_frame_get_buffer (encoder buffer)");
    }
    return frame;
}

// NV12 (Y then interleaved UV) -> YUV420P (separate Y, U, V planes). The two
// frames' linesizes differ: copy plane by plane, row by row. div_ceil for the
// chroma plane so odd dimensions keep the last column/row.
void Nv12ToYuv420p(const AVFrame* src, AVFrame* dst) {
    const size_t w = static_cast<size_t>(src->width);
    const size_t h = static_cast<size_t>(src->height);
    for (size_t y = 0; y < h; ++y) {
        std::memcpy(dst->data[0] + y * static_cast<size_t>(dst->linesize[0]),
                    src->data[0] + y * static_cast<size_t>(src->linesize[0]), w);
    }
    const size_t chromaH = (h + 1) / 2;
    const size_t chromaW = (w + 1) / 2;
    for (size_t y = 0; y < chromaH; ++y) {
        const uint8_t* uv = src->data[1] + y * static_cast<size_t>(src->linesize[1]);
        uint8_t* u = dst->data[1] + y * static_cast<size_t>(dst->linesize[1]);
        uint8_t* v = dst->data[2] + y * static_cast<size_t>(dst->linesize[2]);
        for (size_t x = 0; x < chromaW; ++x) {
            u[x] = uv[2 * x];
            v[x] = uv[2 * x + 1];
        }
    }
}

} // namespace

std::vector<VideoEncoder::EncoderCandidate> VideoEncoder::Candidates(ExportCodec codec,
                                                                      bool softwareFrames) {
    const int d3d11 = AV_PIX_FMT_D3D11;
    const int nv12 = AV_PIX_FMT_NV12;
    const int yuv420p = AV_PIX_FMT_YUV420P;
    std::vector<EncoderCandidate> candidates;
    if (codec == ExportCodec::H264) {
        candidates = {{"h264_amf", d3d11},
                      {"h264_nvenc", d3d11},
                      {"h264_qsv", nv12},
                      {"h264_mf", nv12},
                      {"libopenh264", yuv420p}};
    } else {
        candidates = {{"hevc_amf", d3d11},
                      {"hevc_nvenc", d3d11},
                      {"hevc_qsv", nv12},
                      {"hevc_mf", nv12},
                      {"libkvazaar", yuv420p}};
    }
    if (softwareFrames && !candidates.empty()) {
        std::rotate(candidates.begin(), candidates.end() - 1, candidates.end());
    }
    return candidates;
}

std::unique_ptr<VideoEncoder> VideoEncoder::TryOpen(const EncoderCandidate& candidate, int width,
                                                    int height, int fps, int64_t bitRate,
                                                    AVBufferRef* hwFrames) {
    const AVCodec* encoder = avcodec_find_encoder_by_name(candidate.name);
    if (!encoder) throw std::runtime_error("absent from this ffmpeg build");
    AVCodecContext* ctx = avcodec_alloc_context3(encoder);
    if (!ctx) throw std::runtime_error("avcodec_alloc_context3");
    ctx->width = width;
    ctx->height = height;
    ctx->pix_fmt = static_cast<AVPixelFormat>(candidate.pixFmt);
    ctx->time_base = AVRational{1, fps};
    ctx->framerate = AVRational{fps, 1};
    ctx->bit_rate = bitRate;
    // All outputs are MP4, which wants SPS/PPS (and VPS for HEVC) in extradata
    // rather than inline in the stream.
    ctx->flags |= AV_CODEC_FLAG_GLOBAL_HEADER;
    // Matches rgb2y/rgb2uv in shaders.hlsl: limited-range BT.709.
    TagExportColor(ctx, AVCOL_SPC_BT709);
    if (candidate.pixFmt == AV_PIX_FMT_D3D11) {
        ctx->hw_frames_ctx = av_buffer_ref(hwFrames);
    }
    const int openRet = avcodec_open2(ctx, encoder, nullptr);
    if (openRet < 0) {
        avcodec_free_context(&ctx);
        Check(openRet, "avcodec_open2(enc)");
    }

    std::unique_ptr<VideoEncoder> result(new VideoEncoder());
    result->ctx_ = ctx;
    result->width_ = width;
    result->height_ = height;
    result->name_ = candidate.name;
    try {
        if (candidate.pixFmt != AV_PIX_FMT_D3D11) {
            result->sw_ = AllocSwFrame(static_cast<AVPixelFormat>(candidate.pixFmt), width, height);
            if (candidate.pixFmt != AV_PIX_FMT_NV12) {
                result->nv12_ = AllocSwFrame(AV_PIX_FMT_NV12, width, height);
            }
        }
    } catch (...) {
        // ~VideoEncoder frees ctx_ and any frame allocated so far.
        throw;
    }
    return result;
}

EncoderHwFrames EncoderHwFrames::Create(const Gpu& gpu, int width, int height) {
    AVBufferRef* hwdev = av_hwdevice_ctx_alloc(AV_HWDEVICE_TYPE_D3D11VA);
    if (!hwdev) throw std::runtime_error("enc hwdevice alloc");
    auto* hwdc = reinterpret_cast<AVHWDeviceContext*>(hwdev->data);
    auto* d3dctx = reinterpret_cast<AVD3D11VADeviceContext*>(hwdc->hwctx);
    // Hand FFmpeg one AddRef'd device reference (mirrors clone + forget in Rust).
    gpu.device->AddRef();
    d3dctx->device = gpu.device.Get();
    const int init = av_hwdevice_ctx_init(hwdev);
    if (init < 0) {
        av_buffer_unref(&hwdev);
        Check(init, "enc hwdevice init");
    }

    AVBufferRef* frames = av_hwframe_ctx_alloc(hwdev);
    if (!frames) {
        av_buffer_unref(&hwdev);
        throw std::runtime_error("enc frames alloc");
    }
    auto* fc = reinterpret_cast<AVHWFramesContext*>(frames->data);
    fc->format = AV_PIX_FMT_D3D11;
    fc->sw_format = AV_PIX_FMT_NV12;
    fc->width = width;
    fc->height = height;
    fc->initial_pool_size = 32; // AMF keeps several frames in flight
    // Only this array+bind combo works on the driver: render into our own simple
    // NV12 RT then CopySubresourceRegion into this pool (GPU->GPU).
    auto* d3dFc = reinterpret_cast<AVD3D11VAFramesContext*>(fc->hwctx);
    d3dFc->BindFlags = D3D11_BIND_DECODER | D3D11_BIND_SHADER_RESOURCE;
    const int framesInit = av_hwframe_ctx_init(frames);
    if (framesInit < 0) {
        av_buffer_unref(&frames);
        av_buffer_unref(&hwdev);
        Check(framesInit, "enc frames init");
    }
    EncoderHwFrames result;
    result.hwdev_ = hwdev;
    result.frames_ = frames;
    return result;
}

EncoderHwFrames::EncoderHwFrames(EncoderHwFrames&& other) noexcept
    : hwdev_(other.hwdev_), frames_(other.frames_) {
    other.hwdev_ = nullptr;
    other.frames_ = nullptr;
}

EncoderHwFrames& EncoderHwFrames::operator=(EncoderHwFrames&& other) noexcept {
    if (this != &other) {
        if (frames_) av_buffer_unref(&frames_);
        if (hwdev_) av_buffer_unref(&hwdev_);
        hwdev_ = other.hwdev_;
        frames_ = other.frames_;
        other.hwdev_ = nullptr;
        other.frames_ = nullptr;
    }
    return *this;
}

EncoderHwFrames::~EncoderHwFrames() {
    if (frames_) av_buffer_unref(&frames_);
    if (hwdev_) av_buffer_unref(&hwdev_);
}

std::unique_ptr<VideoEncoder> VideoEncoder::Open(ExportCodec codec, int width, int height, int fps,
                                                 int64_t bitRate, AVBufferRef* hwFrames) {
    const char* forcedEnv = std::getenv("WINDOWREC_EXPORT_ENCODER");
    const std::string forced = forcedEnv ? forcedEnv : "";
    const bool hasForced = forcedEnv && *forcedEnv;
    std::vector<std::string> refused;
    for (const EncoderCandidate& candidate : Candidates(codec, hwFrames == nullptr)) {
        const std::string name = candidate.name;
        if (hasForced && forced != name) continue;
        // Without a D3D11 pool (CPU backend), zero-copy candidates have nothing
        // to consume: reject them here rather than passing a null hw_frames_ctx.
        if (hwFrames == nullptr && candidate.pixFmt == AV_PIX_FMT_D3D11) {
            refused.push_back(name + ": no D3D11 pool (CPU backend)");
            continue;
        }
        std::unique_ptr<VideoEncoder> encoder;
        try {
            encoder = TryOpen(candidate, width, height, fps, bitRate, hwFrames);
        } catch (const std::exception& error) {
            refused.push_back(name + ": " + error.what());
            continue;
        }
        std::string skipped;
        if (!refused.empty()) {
            skipped = " - skipped: ";
            for (size_t i = 0; i < refused.size(); ++i) {
                if (i) skipped += " ; ";
                skipped += refused[i];
            }
        }
        fprintf(stderr, "[pipeline] video encoder: %s (%s)%s\n", name.c_str(),
                encoder->zeroCopy() ? "D3D11 textures, zero-copy" : "system frames",
                skipped.c_str());
        return encoder;
    }
    if (hasForced) {
        if (refused.empty()) {
            throw std::runtime_error("WINDOWREC_EXPORT_ENCODER=" + forced +
                                     " names no candidate of this codec");
        }
        throw std::runtime_error("WINDOWREC_EXPORT_ENCODER=" + forced +
                                 " unusable here: " + refused[0]);
    }
    std::string joined;
    for (size_t i = 0; i < refused.size(); ++i) {
        if (i) joined += " ; ";
        joined += refused[i];
    }
    throw std::runtime_error("no usable video encoder on this machine: " + joined);
}

VideoEncoder::~VideoEncoder() {
    if (ctx_) avcodec_free_context(&ctx_);
    if (sw_) av_frame_free(&sw_);
    if (nv12_) av_frame_free(&nv12_);
}

void VideoEncoder::Send(AVFrame* frame) {
    if (!sw_ || !frame) {
        Check(avcodec_send_frame(ctx_, frame), "send_frame");
        return;
    }
    // The encoder keeps references to frames in flight: never write over them.
    Check(av_frame_make_writable(sw_), "frame_make_writable");
    AVFrame* landing = nv12_ ? nv12_ : sw_;
    Check(av_hwframe_transfer_data(landing, frame, 0), "hwframe_transfer_data");
    if (nv12_) Nv12ToYuv420p(nv12_, sw_);
    sw_->pts = frame->pts;
    Check(avcodec_send_frame(ctx_, sw_), "send_frame");
}

void VideoEncoder::SendComposited(
    const std::function<void(uint8_t*, int, uint8_t*, int)>& readNv12, int64_t pts) {
    if (!sw_) {
        throw std::runtime_error("SendComposited called on a zero-copy encoder");
    }
    Check(av_frame_make_writable(sw_), "frame_make_writable");
    AVFrame* landing = nv12_ ? nv12_ : sw_;
    readNv12(landing->data[0], landing->linesize[0], landing->data[1], landing->linesize[1]);
    if (nv12_) Nv12ToYuv420p(nv12_, sw_);
    sw_->pts = pts;
    Check(avcodec_send_frame(ctx_, sw_), "send_frame");
}

} // namespace windowrec
