#include "aac_encoder.h"

#include <algorithm>
#include <cerrno>
#include <cstdint>
#include <cstring>
#include <stdexcept>
#include <string>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/channel_layout.h>
#include <libavutil/error.h>
#include <libavutil/frame.h>
#include <libavutil/samplefmt.h>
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

struct FrameGuard {
    AVFrame* frame = nullptr;
    ~FrameGuard() {
        if (frame) av_frame_free(&frame);
    }
};

} // namespace

AacEncoder::AacEncoder(AVFormatContext* output) {
    const AVCodec* codec = avcodec_find_encoder_by_name("aac");
    if (!codec) throw std::runtime_error("aac encoder not found");
    AVCodecContext* context = avcodec_alloc_context3(codec);
    if (!context) throw std::runtime_error("aac avcodec_alloc_context3");
    context->sample_fmt = AV_SAMPLE_FMT_FLTP;
    context->sample_rate = kAudioEncodeSampleRate;
    context->bit_rate = kAudioEncodeBitrate;
    context->time_base = AVRational{1, kAudioEncodeSampleRate};
    av_channel_layout_default(&context->ch_layout, kAudioEncodeChannels);
    try {
        Check(avcodec_open2(context, codec, nullptr), "aac avcodec_open2");
        AVStream* stream = avformat_new_stream(output, nullptr);
        if (!stream) throw std::runtime_error("aac avformat_new_stream");
        Check(avcodec_parameters_from_context(stream->codecpar, context),
              "aac parameters_from_context");
        stream->time_base = context->time_base;
        AVPacket* packet = av_packet_alloc();
        if (!packet) throw std::runtime_error("aac av_packet_alloc");
        context_ = context;
        stream_ = stream;
        packet_ = packet;
    } catch (...) {
        avcodec_free_context(&context);
        throw;
    }
}

AacEncoder::~AacEncoder() {
    if (packet_) av_packet_free(&packet_);
    if (context_) avcodec_free_context(&context_);
}

void AacEncoder::Encode(const std::array<std::vector<float>, kAudioEncodeChannels>& pcm,
                        AVFormatContext* output) {
    const size_t totalSamples = pcm[0].size();
    const size_t frameSize =
        context_->frame_size > 0 ? static_cast<size_t>(context_->frame_size) : 1024u;
    size_t offset = 0;
    while (offset < totalSamples) {
        const size_t sampleCount = std::min(frameSize, totalSamples - offset);
        FrameGuard guard;
        guard.frame = av_frame_alloc();
        if (!guard.frame) throw std::runtime_error("aac av_frame_alloc");
        AVFrame* frame = guard.frame;
        frame->format = static_cast<int>(context_->sample_fmt);
        frame->sample_rate = kAudioEncodeSampleRate;
        frame->nb_samples = static_cast<int>(sampleCount);
        Check(av_channel_layout_copy(&frame->ch_layout, &context_->ch_layout),
              "aac channel_layout_copy");
        Check(av_frame_get_buffer(frame, 0), "aac frame_get_buffer");
        Check(av_frame_make_writable(frame), "aac frame_make_writable");
        for (int channel = 0; channel < kAudioEncodeChannels; ++channel) {
            auto* destination = reinterpret_cast<float*>(frame->extended_data[channel]);
            std::fill_n(destination, sampleCount, 0.0f);
            const std::vector<float>& source = pcm[channel];
            const size_t available =
                offset < source.size() ? std::min(source.size() - offset, sampleCount) : 0;
            if (available > 0) {
                std::copy_n(source.data() + offset, available, destination);
            }
        }
        frame->pts = static_cast<int64_t>(offset);
        Check(avcodec_send_frame(context_, frame), "aac send_frame");
        Drain(output);
        offset += sampleCount;
    }
    Check(avcodec_send_frame(context_, nullptr), "aac flush");
    Drain(output);
}

void AacEncoder::Drain(AVFormatContext* output) {
    while (true) {
        const int ret = avcodec_receive_packet(context_, packet_);
        if (ret == AVERROR(EAGAIN) || ret == AVERROR_EOF) return;
        Check(ret, "aac receive_packet");
        packet_->stream_index = stream_->index;
        av_packet_rescale_ts(packet_, context_->time_base, stream_->time_base);
        Check(av_interleaved_write_frame(output, packet_), "aac interleaved_write_frame");
        av_packet_unref(packet_);
    }
}

} // namespace windowrec
