#ifndef __STDC_CONSTANT_MACROS
#define __STDC_CONSTANT_MACROS
#endif

#include "audio_filter.h"

#include <algorithm>
#include <cerrno>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <limits>
#include <string>
#include <utility>
#include <vector>

extern "C" {
#include <libavfilter/avfilter.h>
#include <libavfilter/buffersink.h>
#include <libavfilter/buffersrc.h>
#include <libavutil/channel_layout.h>
#include <libavutil/error.h>
#include <libavutil/frame.h>
#include <libavutil/opt.h>
#include <libavutil/samplefmt.h>
}

namespace windowrec {
namespace {

constexpr size_t kAtempoMaxStages = 8;
constexpr size_t kAtempoFeedChunk = 4096;
constexpr size_t kAtempoPrimeTail = 4096;
constexpr size_t kAtempoLengthGuard = 64;

struct FilterGraphGuard {
    AVFilterGraph* graph = nullptr;
    ~FilterGraphGuard() {
        if (graph) avfilter_graph_free(&graph);
    }
};

struct FrameGuard {
    AVFrame* frame = nullptr;
    ~FrameGuard() {
        if (frame) av_frame_free(&frame);
    }
};

size_t AtempoPrimeTailFor(const std::vector<double>& factors, double speed) {
    const size_t speedCeil = static_cast<size_t>(std::max(1.0, std::ceil(speed)));
    if (factors.size() + 1 > std::numeric_limits<size_t>::max() / kAtempoPrimeTail) {
        return std::numeric_limits<size_t>::max();
    }
    const size_t first = kAtempoPrimeTail * (factors.size() + 1);
    if (speedCeil > 0 && first > std::numeric_limits<size_t>::max() / speedCeil) {
        return std::numeric_limits<size_t>::max();
    }
    return first * speedCeil;
}

// Drains the sink into stretched, keeping at most `keep` samples per plane,
// while counting everything the chain produced into `produced`. Returns
// true on EOF, false when nothing is ready (EAGAIN), nullopt on a real failure.
std::optional<bool> AtempoDrain(AVFilterContext* sinkCtx, AVFrame* frame,
                                std::array<std::vector<float>, kAtempoChannels>& stretched,
                                size_t keep, size_t& produced) {
    while (true) {
        const int ret = av_buffersink_get_frame(sinkCtx, frame);
        if (ret == AVERROR(EAGAIN)) return false;
        if (ret == AVERROR_EOF) return true;
        if (ret < 0) {
            fprintf(stderr,
                    "[windowrec-compositor] atempo: av_buffersink_get_frame failed (ret=%d), "
                    "falling back to WSOLA\n",
                    ret);
            return std::nullopt;
        }
        const size_t count = static_cast<size_t>(std::max(frame->nb_samples, 0));
        const size_t channels = static_cast<size_t>(std::max(frame->ch_layout.nb_channels, 0));
        // The chain is pinned to interleaved flt end to end; any other format
        // means negotiation inserted something unexpected.
        if (frame->format != AV_SAMPLE_FMT_FLT || channels != kAtempoChannels) {
            fprintf(stderr,
                    "[windowrec-compositor] atempo: unexpected output frame (format=%d "
                    "channels=%zu), falling back to WSOLA\n",
                    frame->format, channels);
            av_frame_unref(frame);
            return std::nullopt;
        }
        const size_t room = keep > stretched[0].size() ? keep - stretched[0].size() : 0;
        const size_t wanted = std::min(count, room);
        if (wanted > 0) {
            const auto* interleaved = reinterpret_cast<const float*>(frame->extended_data[0]);
            for (size_t channel = 0; channel < kAtempoChannels; ++channel) {
                auto& plane = stretched[channel];
                plane.reserve(plane.size() + wanted);
                for (size_t index = 0; index < wanted; ++index) {
                    plane.push_back(interleaved[index * kAtempoChannels + channel]);
                }
            }
        }
        produced += count;
        av_frame_unref(frame);
    }
}

std::optional<size_t> AtempoPass(
    const std::array<std::vector<float>, kAtempoChannels>& pcm,
    const std::vector<double>& factors, size_t primeTail, size_t keep,
    std::array<std::vector<float>, kAtempoChannels>& stretched) {
    FilterGraphGuard graphGuard;
    graphGuard.graph = avfilter_graph_alloc();
    AVFilterGraph* graph = graphGuard.graph;
    if (!graph) return std::nullopt;

    const AVFilter* abuffer = avfilter_get_by_name("abuffer");
    const AVFilter* abuffersink = avfilter_get_by_name("abuffersink");
    const AVFilter* atempo = avfilter_get_by_name("atempo");
    if (!abuffer || !abuffersink || !atempo) return std::nullopt;

    auto createFilter = [&](const AVFilter* filter, const std::string& name, const char* args,
                            const std::vector<std::pair<const char*, const char*>>& options)
        -> AVFilterContext* {
        AVFilterContext* ctx = avfilter_graph_alloc_filter(graph, filter, name.c_str());
        if (!ctx) {
            fprintf(stderr, "[windowrec-compositor] atempo: alloc_filter(%s) returned null\n",
                    name.c_str());
            return nullptr;
        }
        // Typed options go between alloc and init: avfilter_init_str freezes
        // negotiation. Failure is not fatal; the abuffer already carries the
        // format and the drain checks the received format anyway.
        for (const auto& option : options) {
            const int ret =
                av_opt_set(ctx, option.first, option.second, AV_OPT_SEARCH_CHILDREN);
            if (ret < 0) {
                fprintf(stderr,
                        "[windowrec-compositor] atempo: av_opt_set(%s.%s=%s) failed (ret=%d), "
                        "negotiation left open\n",
                        name.c_str(), option.first, option.second, ret);
            }
        }
        const int ret = avfilter_init_str(ctx, args);
        if (ret < 0) {
            fprintf(stderr,
                    "[windowrec-compositor] atempo: init_str(%s, %s) failed (ret=%d)\n",
                    name.c_str(), args ? args : "", ret);
            return nullptr;
        }
        return ctx;
    };

    const int rate = kAtempoSampleRate;
    const std::string srcArgs = "time_base=1/" + std::to_string(rate) +
                                ":sample_rate=" + std::to_string(rate) +
                                ":sample_fmt=flt:channel_layout=stereo";
    AVFilterContext* srcCtx = createFilter(abuffer, "in", srcArgs.c_str(), {});
    AVFilterContext* sinkCtx =
        createFilter(abuffersink, "out", nullptr, {{"sample_fmts", "flt"}});
    if (!srcCtx || !sinkCtx) return std::nullopt;

    AVFilterContext* previous = srcCtx;
    for (size_t index = 0; index < factors.size(); ++index) {
        char factorBuf[64];
        std::snprintf(factorBuf, sizeof(factorBuf), "%.17g", factors[index]);
        const std::string stageName = "atempo" + std::to_string(index);
        AVFilterContext* stage = createFilter(atempo, stageName, factorBuf, {});
        if (!stage) return std::nullopt;
        if (avfilter_link(previous, 0, stage, 0) < 0) {
            fprintf(stderr,
                    "[windowrec-compositor] atempo: avfilter_link failed at stage %zu\n", index);
            return std::nullopt;
        }
        previous = stage;
    }
    if (avfilter_link(previous, 0, sinkCtx, 0) < 0) {
        fprintf(stderr,
                "[windowrec-compositor] atempo: avfilter_link to the sink failed\n");
        return std::nullopt;
    }
    if (avfilter_graph_config(graph, nullptr) < 0) {
        fprintf(stderr, "[windowrec-compositor] atempo: avfilter_graph_config failed\n");
        return std::nullopt;
    }

    FrameGuard sinkFrame;
    sinkFrame.frame = av_frame_alloc();
    if (!sinkFrame.frame) return std::nullopt;

    const size_t sourceSamples = pcm[0].size();
    const size_t totalInput =
        sourceSamples > std::numeric_limits<size_t>::max() - primeTail
            ? std::numeric_limits<size_t>::max()
            : sourceSamples + primeTail;
    size_t offset = 0;
    size_t produced = 0;
    bool drainedToEof = false;
    while (offset < totalInput) {
        const size_t count = std::min(kAtempoFeedChunk, totalInput - offset);
        FrameGuard feed;
        feed.frame = av_frame_alloc();
        if (!feed.frame) {
            fprintf(stderr, "[windowrec-compositor] atempo: av_frame_alloc (feed) failed\n");
            return std::nullopt;
        }
        feed.frame->format = AV_SAMPLE_FMT_FLT;
        feed.frame->sample_rate = rate;
        feed.frame->nb_samples = static_cast<int>(count);
        av_channel_layout_default(&feed.frame->ch_layout, static_cast<int>(kAtempoChannels));
        if (av_frame_get_buffer(feed.frame, 0) < 0) {
            fprintf(stderr,
                    "[windowrec-compositor] atempo: av_frame_get_buffer (feed) failed\n");
            return std::nullopt;
        }
        auto* destination = reinterpret_cast<float*>(feed.frame->extended_data[0]);
        std::fill_n(destination, count * kAtempoChannels, 0.0f);
        for (size_t channel = 0; channel < kAtempoChannels; ++channel) {
            if (channel >= pcm.size()) continue;
            const auto& plane = pcm[channel];
            const size_t available =
                offset < plane.size() ? std::min(plane.size() - offset, count) : 0;
            for (size_t index = 0; index < available; ++index) {
                destination[index * kAtempoChannels + channel] = plane[offset + index];
            }
        }
        feed.frame->pts = static_cast<int64_t>(offset);
        const int ret = av_buffersrc_add_frame(srcCtx, feed.frame);
        av_frame_free(&feed.frame);
        if (ret < 0) {
            fprintf(stderr,
                    "[windowrec-compositor] atempo: av_buffersrc_add_frame (offset=%zu) failed "
                    "(ret=%d)\n",
                    offset, ret);
            return std::nullopt;
        }
        offset += count;
        const std::optional<bool> drained =
            AtempoDrain(sinkCtx, sinkFrame.frame, stretched, keep, produced);
        if (!drained.has_value()) return std::nullopt;
        if (*drained) {
            drainedToEof = true;
            break;
        }
    }

    if (!drainedToEof) {
        if (av_buffersrc_add_frame(srcCtx, nullptr) < 0) {
            fprintf(stderr,
                    "[windowrec-compositor] atempo: buffersrc flush failed, falling back to "
                    "WSOLA\n");
            return std::nullopt;
        }
        const std::optional<bool> drained =
            AtempoDrain(sinkCtx, sinkFrame.frame, stretched, keep, produced);
        if (!drained.has_value()) return std::nullopt;
    }
    return produced;
}

} // namespace

std::optional<std::vector<double>> AtempoFactors(double speed) {
    if (!std::isfinite(speed) || speed <= 0.0) return std::nullopt;
    std::vector<double> factors;
    double remaining = speed;
    while (remaining > 100.0 || remaining < 0.5) {
        if (factors.size() >= kAtempoMaxStages) return std::nullopt;
        if (remaining > 100.0) {
            factors.push_back(100.0);
            remaining /= 100.0;
        } else {
            factors.push_back(0.5);
            remaining /= 0.5;
        }
    }
    factors.push_back(remaining);
    return factors;
}

std::optional<std::array<std::vector<float>, kAtempoChannels>> StretchPcmWithAtempo(
    const std::array<std::vector<float>, kAtempoChannels>& pcm, size_t targetSamples,
    double speed) {
    if (!std::isfinite(speed) || speed <= 0.0 || targetSamples == 0) return std::nullopt;
    const size_t sourceSamples = pcm[0].size();
    if (sourceSamples == 0) return std::nullopt;

    auto factors = AtempoFactors(speed);
    if (!factors.has_value()) return std::nullopt;
    const size_t primeTail = AtempoPrimeTailFor(*factors, speed);
    std::array<std::vector<float>, kAtempoChannels> stretched;
    for (auto& plane : stretched) plane.reserve(targetSamples);
    const std::optional<size_t> produced =
        AtempoPass(pcm, *factors, primeTail, targetSamples, stretched);
    if (!produced.has_value()) return std::nullopt;

    const double expectedValue =
        static_cast<double>(sourceSamples + primeTail) / speed;
    const size_t expected =
        expectedValue >= 0.0
            ? static_cast<size_t>(std::llround(expectedValue))
            : 0;
    const size_t shortfall = expected > *produced ? expected - *produced : 0;

    if (shortfall > 0) {
        const size_t correctedTarget = targetSamples + shortfall + kAtempoLengthGuard;
        const double correctedSpeed =
            static_cast<double>(sourceSamples) / static_cast<double>(correctedTarget);
        auto correctedFactors = AtempoFactors(correctedSpeed);
        if (!correctedFactors.has_value()) return std::nullopt;
        const size_t correctedTail = AtempoPrimeTailFor(*correctedFactors, correctedSpeed);
        std::array<std::vector<float>, kAtempoChannels> corrected;
        for (auto& plane : corrected) plane.reserve(targetSamples);
        const std::optional<size_t> correctedProduced =
            AtempoPass(pcm, *correctedFactors, correctedTail, targetSamples, corrected);
        if (!correctedProduced.has_value()) return std::nullopt;
        if (corrected[0].size() >= targetSamples) stretched = std::move(corrected);
    }

    if (stretched[0].size() < targetSamples) {
        fprintf(stderr,
                "[windowrec-compositor] atempo: output of %zu samples for a target of %zu "
                "(speed %g, %zu stages), falling back to WSOLA\n",
                stretched[0].size(), targetSamples, speed, factors->size());
        return std::nullopt;
    }
    return stretched;
}

} // namespace windowrec
