#include "audio_decode.h"

#include <algorithm>
#include <cerrno>
#include <cmath>
#include <cstdint>
#include <cstring>
#include <limits>
#include <memory>
#include <stdexcept>
#include <string>
#include <vector>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/channel_layout.h>
#include <libavutil/error.h>
#include <libavutil/frame.h>
#include <libavutil/samplefmt.h>
#include <libswresample/swresample.h>
}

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

void CheckCancelled(const std::function<bool()>& isCancelled) {
    if (isCancelled && isCancelled()) throw ExportCancelled();
}

struct FormatGuard {
    AVFormatContext* fmt = nullptr;
    ~FormatGuard() {
        if (fmt) avformat_close_input(&fmt);
    }
};

struct PacketFrameGuard {
    AVPacket* pkt = nullptr;
    AVFrame* frame = nullptr;
    ~PacketFrameGuard() {
        if (frame) av_frame_free(&frame);
        if (pkt) av_packet_free(&pkt);
    }
};

struct Track {
    int streamIndex = -1;
    AVCodecContext* dctx = nullptr;
    double tbSec = 0.0;
    SwrContext* resampler = nullptr;
    int inputRate = 0;
    std::array<std::vector<float>, kAudioOutputChannels> decoded;
    bool hasOrigin = false;
    double originSec = 0.0;
    bool reachedEnd = false;
    bool decoderEof = false;

    Track() {
        for (auto& plane : decoded) plane.clear();
    }
    ~Track() {
        if (resampler) swr_free(&resampler);
        if (dctx) avcodec_free_context(&dctx);
    }
    Track(const Track&) = delete;
    Track& operator=(const Track&) = delete;
};

void InitResampler(Track& track, AVFrame* frame) {
    AVChannelLayout outputLayout = {};
    av_channel_layout_default(&outputLayout, static_cast<int>(kAudioOutputChannels));
    AVChannelLayout fallbackLayout = {};
    const AVChannelLayout* inputLayout = nullptr;
    if (frame->ch_layout.nb_channels > 0) {
        inputLayout = &frame->ch_layout;
    } else if (track.dctx->ch_layout.nb_channels > 0) {
        inputLayout = &track.dctx->ch_layout;
    } else {
        av_channel_layout_default(&fallbackLayout, 1);
        inputLayout = &fallbackLayout;
    }
    const int inputRate = frame->sample_rate > 0 ? frame->sample_rate : track.dctx->sample_rate;
    if (inputRate <= 0) {
        av_channel_layout_uninit(&outputLayout);
        av_channel_layout_uninit(&fallbackLayout);
        throw std::runtime_error("invalid source audio sample rate");
    }

    SwrContext* ctx = nullptr;
    const int ret = swr_alloc_set_opts2(
        &ctx, &outputLayout, AV_SAMPLE_FMT_FLTP, kAudioOutputSampleRate, inputLayout,
        static_cast<AVSampleFormat>(frame->format), inputRate, 0, nullptr);
    av_channel_layout_uninit(&outputLayout);
    av_channel_layout_uninit(&fallbackLayout);
    if (ret < 0) {
        if (ctx) swr_free(&ctx);
        Check(ret, "swr_alloc_set_opts2");
    }
    if (!ctx) throw std::runtime_error("swr_alloc_set_opts2: null context");
    const int initRet = swr_init(ctx);
    if (initRet < 0) {
        swr_free(&ctx);
        Check(initRet, "swr_init");
    }
    track.resampler = ctx;
    track.inputRate = inputRate;
}

void ResamplerPush(Track& track, AVFrame* frame) {
    const int outCapacity = std::max(swr_get_out_samples(track.resampler, frame->nb_samples), 1);
    std::array<std::vector<float>, kAudioOutputChannels> planes;
    for (auto& plane : planes) plane.assign(static_cast<size_t>(outCapacity), 0.0f);
    uint8_t* outPtrs[4] = {nullptr, nullptr, nullptr, nullptr};
    for (size_t ch = 0; ch < kAudioOutputChannels; ++ch) {
        outPtrs[ch] = reinterpret_cast<uint8_t*>(planes[ch].data());
    }
    const uint8_t* const* inPtrs = reinterpret_cast<const uint8_t* const*>(frame->extended_data);
    const int converted = swr_convert(track.resampler, outPtrs, outCapacity, inPtrs,
                                      frame->nb_samples);
    Check(converted, "swr_convert");
    for (size_t ch = 0; ch < kAudioOutputChannels; ++ch) {
        track.decoded[ch].insert(track.decoded[ch].end(), planes[ch].begin(),
                                 planes[ch].begin() + converted);
    }
}

void ResamplerFlush(Track& track) {
    while (true) {
        const int64_t delay = swr_get_delay(track.resampler, track.inputRate);
        if (delay <= 0) break;
        const int64_t capacity = ((delay * kAudioOutputSampleRate) + track.inputRate - 1) /
                                     track.inputRate +
                                 32;
        const int outCapacity = static_cast<int>(std::max<int64_t>(capacity, 1));
        std::array<std::vector<float>, kAudioOutputChannels> planes;
        for (auto& plane : planes) plane.assign(static_cast<size_t>(outCapacity), 0.0f);
        uint8_t* outPtrs[4] = {nullptr, nullptr, nullptr, nullptr};
        for (size_t ch = 0; ch < kAudioOutputChannels; ++ch) {
            outPtrs[ch] = reinterpret_cast<uint8_t*>(planes[ch].data());
        }
        const int converted = swr_convert(track.resampler, outPtrs, outCapacity, nullptr, 0);
        Check(converted, "swr_convert(flush)");
        if (converted == 0) break;
        for (size_t ch = 0; ch < kAudioOutputChannels; ++ch) {
            track.decoded[ch].insert(track.decoded[ch].end(), planes[ch].begin(),
                                     planes[ch].begin() + converted);
        }
    }
}

bool TrimDecodedWindow(std::array<std::vector<float>, kAudioOutputChannels>& pcm, size_t start,
                       size_t len) {
    const size_t end = start > std::numeric_limits<size_t>::max() - len
                           ? std::numeric_limits<size_t>::max()
                           : start + len;
    for (const auto& plane : pcm) {
        if (plane.size() < end) return false;
    }
    for (auto& plane : pcm) {
        if (start != 0) std::memmove(plane.data(), plane.data() + start, len * sizeof(float));
        plane.resize(len);
    }
    return true;
}

AudioWindowResult MixAlignedTracks(const std::vector<std::unique_ptr<Track>>& tracks,
                                   double sourceStartSec, size_t targetSamples) {
    AudioWindowResult result;
    for (auto& ch : result.pcm) ch.assign(targetSamples, 0.0f);
    for (const auto& trackPtr : tracks) {
        const Track& track = *trackPtr;
        const double originSec = track.hasOrigin ? track.originSec : sourceStartSec;
        const int64_t relativeStart =
            static_cast<int64_t>(std::llround((sourceStartSec - originSec) * kAudioOutputSampleRate));
        size_t srcStart = 0;
        size_t dstStart = 0;
        if (relativeStart >= 0) {
            srcStart = static_cast<size_t>(relativeStart);
        } else {
            dstStart = static_cast<size_t>(-relativeStart);
        }
        for (size_t ch = 0; ch < kAudioOutputChannels; ++ch) {
            const auto& decoded = track.decoded[ch];
            if (srcStart >= decoded.size() || dstStart >= targetSamples) continue;
            const size_t count =
                std::min(decoded.size() - srcStart, targetSamples - dstStart);
            for (size_t offset = 0; offset < count; ++offset) {
                result.pcm[ch][dstStart + offset] += decoded[srcStart + offset];
            }
        }
    }
    return result;
}

} // namespace

std::optional<AudioWindowResult> DecodeClipAudioWindow(
    const std::string& path, double sourceStartSec, double sourceEndSec,
    const std::function<bool()>& isCancelled) {
    CheckCancelled(isCancelled);
    FormatGuard fmt;
    Check(avformat_open_input(&fmt.fmt, path.c_str(), nullptr, nullptr), "audio open_input");
    Check(avformat_find_stream_info(fmt.fmt, nullptr), "audio find_stream_info");

    size_t audioStreamCount = 0;
    std::vector<std::unique_ptr<Track>> tracks;
    for (int index = 0; index < static_cast<int>(fmt.fmt->nb_streams); ++index) {
        AVStream* stream = fmt.fmt->streams[index];
        if (!stream || !stream->codecpar) continue;
        AVCodecParameters* codecpar = stream->codecpar;
        if (codecpar->codec_type != AVMEDIA_TYPE_AUDIO) continue;
        ++audioStreamCount;
        // A track we cannot open is skipped, not fatal; the check below keeps
        // a container with no decodable track from going silent.
        const AVCodec* decoder = avcodec_find_decoder(codecpar->codec_id);
        if (!decoder) continue;
        auto track = std::make_unique<Track>();
        track->streamIndex = index;
        track->dctx = avcodec_alloc_context3(decoder);
        if (!track->dctx) throw std::runtime_error("audio avcodec_alloc_context3");
        if (avcodec_parameters_to_context(track->dctx, codecpar) < 0 ||
            avcodec_open2(track->dctx, decoder, nullptr) < 0) {
            continue;
        }
        const AVRational timeBase = stream->time_base;
        track->tbSec =
            timeBase.den != 0 ? static_cast<double>(timeBase.num) / timeBase.den : 0.0;
        tracks.push_back(std::move(track));
    }
    if (tracks.empty()) {
        if (audioStreamCount > 0) {
            throw std::runtime_error("audio: " + std::to_string(audioStreamCount) +
                                     " track(s) present, none decodable");
        }
        return std::nullopt;
    }

    // One seek repositions the whole container; flush every decoder after.
    const double seekTbSec = tracks[0]->tbSec;
    if (seekTbSec > 0.0) {
        const int64_t target = static_cast<int64_t>(std::floor(sourceStartSec / seekTbSec));
        if (av_seek_frame(fmt.fmt, tracks[0]->streamIndex, target, AVSEEK_FLAG_BACKWARD) >= 0) {
            for (auto& track : tracks) avcodec_flush_buffers(track->dctx);
        }
    }

    PacketFrameGuard guards;
    guards.pkt = av_packet_alloc();
    guards.frame = av_frame_alloc();
    if (!guards.pkt || !guards.frame) {
        throw std::runtime_error("audio packet/frame allocation failed");
    }
    bool inputEof = false;
    bool cancelled = false;

    auto anyActive = [&]() {
        for (const auto& track : tracks) {
            if (!track->reachedEnd && !track->decoderEof) return true;
        }
        return false;
    };

    while (anyActive()) {
        if (isCancelled && isCancelled()) {
            cancelled = true;
            break;
        }
        if (!inputEof) {
            const int read = av_read_frame(fmt.fmt, guards.pkt);
            if (read == AVERROR_EOF) {
                for (auto& track : tracks) avcodec_send_packet(track->dctx, nullptr);
                inputEof = true;
            } else {
                Check(read, "audio av_read_frame");
                const int packetStream = guards.pkt->stream_index;
                for (auto& track : tracks) {
                    if (track->streamIndex == packetStream && !track->reachedEnd) {
                        Check(avcodec_send_packet(track->dctx, guards.pkt), "audio send_packet");
                        break;
                    }
                }
                av_packet_unref(guards.pkt);
            }
        }

        for (auto& track : tracks) {
            if (track->reachedEnd || track->decoderEof) continue;
            while (true) {
                const int ret = avcodec_receive_frame(track->dctx, guards.frame);
                if (ret == AVERROR_EOF) {
                    track->decoderEof = true;
                    break;
                }
                if (ret == AVERROR(EAGAIN)) {
                    if (inputEof) track->decoderEof = true;
                    break;
                }
                Check(ret, "audio receive_frame");
                const int64_t pts = guards.frame->best_effort_timestamp;
                const double frameSec =
                    (pts != INT64_MIN && track->tbSec > 0.0)
                        ? static_cast<double>(pts) * track->tbSec
                        : (track->hasOrigin ? track->originSec : sourceStartSec);
                if (frameSec >= sourceEndSec) {
                    track->reachedEnd = true;
                    av_frame_unref(guards.frame);
                    break;
                }
                if (!track->hasOrigin) {
                    track->hasOrigin = true;
                    track->originSec = frameSec;
                }
                if (!track->resampler) InitResampler(*track, guards.frame);
                ResamplerPush(*track, guards.frame);
                av_frame_unref(guards.frame);
            }
        }
    }

    if (!cancelled) {
        for (auto& track : tracks) {
            if (track->resampler) ResamplerFlush(*track);
        }
    }

    // Free packet/frame/format before returning the decoded PCM.
    if (guards.frame) av_frame_free(&guards.frame);
    if (guards.pkt) av_packet_free(&guards.pkt);
    if (fmt.fmt) avformat_close_input(&fmt.fmt);
    if (cancelled) throw ExportCancelled();

    const size_t targetSamples = static_cast<size_t>(std::llround(
        std::max(sourceEndSec - sourceStartSec, 0.0) * kAudioOutputSampleRate));
    bool more = false;
    for (const auto& track : tracks) {
        if (track->reachedEnd) more = true;
    }

    if (tracks.size() == 1) {
        Track& track = *tracks[0];
        const double origin = track.hasOrigin ? track.originSec : sourceStartSec;
        const double start = std::round((sourceStartSec - origin) * kAudioOutputSampleRate);
        if (start >= 0.0 &&
            TrimDecodedWindow(track.decoded, static_cast<size_t>(start), targetSamples)) {
            AudioWindowResult result;
            result.pcm = std::move(track.decoded);
            result.more = more;
            return result;
        }
    }
    AudioWindowResult result = MixAlignedTracks(tracks, sourceStartSec, targetSamples);
    result.more = more;
    return result;
}

} // namespace windowrec
