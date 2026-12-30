#include "mp4_export.h"

#include <cerrno>
#include <stdexcept>
#include <string>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/error.h>
#include <libavutil/frame.h>
#include <libavutil/mathematics.h>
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

} // namespace

Mp4ExportSink::Mp4ExportSink(ExportCodec codec, uint32_t width, uint32_t height, int fps,
                             int64_t bitRate, const std::string& outputPath,
                             EncoderHwFrames* hwFrames)
    : hwFrames_(hwFrames) {
    encoder_ = VideoEncoder::Open(codec, static_cast<int>(width), static_cast<int>(height), fps,
                                  bitRate, hwFrames ? hwFrames->frames() : nullptr);
    try {
        Check(avformat_alloc_output_context2(&octx_, nullptr, nullptr, outputPath.c_str()),
              "alloc_output_context2");
        if (!octx_) throw std::runtime_error("alloc_output_context2 returned null");
        videoStream_ = avformat_new_stream(octx_, nullptr);
        if (!videoStream_) throw std::runtime_error("video avformat_new_stream");
        Check(avcodec_parameters_from_context(videoStream_->codecpar, encoder_->context()),
              "params_from_ctx");
        videoStream_->time_base = encoder_->context()->time_base;
        // Both streams exist before the MP4 header: AAC stays open through the
        // render, then receives assembled PCM from actual frame counts.
        audioEncoder_ = std::make_unique<AacEncoder>(octx_);
        Check(avio_open(&pb_, outputPath.c_str(), AVIO_FLAG_WRITE), "avio_open");
        octx_->pb = pb_;
        Check(avformat_write_header(octx_, nullptr), "write_header");
        packet_ = av_packet_alloc();
        if (!packet_) throw std::runtime_error("av_packet_alloc");
    } catch (...) {
        Cleanup();
        throw;
    }
}

Mp4ExportSink::~Mp4ExportSink() { Cleanup(); }

void Mp4ExportSink::Cleanup() {
    encoder_.reset();
    audioEncoder_.reset();
    if (packet_) av_packet_free(&packet_);
    if (pb_) avio_closep(&pb_);
    if (octx_) {
        avformat_free_context(octx_);
        octx_ = nullptr;
    }
}

const std::string& Mp4ExportSink::encoderName() const { return encoder_->name(); }
bool Mp4ExportSink::zeroCopy() const { return encoder_->zeroCopy(); }

void Mp4ExportSink::Drain() {
    AVCodecContext* ectx = encoder_->context();
    while (true) {
        const int r = avcodec_receive_packet(ectx, packet_);
        if (r == AVERROR(EAGAIN) || r == AVERROR_EOF) return;
        Check(r, "receive_packet");
        packet_->stream_index = videoStream_->index;
        // A packet without duration ends the MP4 edit list on its pts, dropping
        // the last frame; time base is 1/fps so one tick = one frame.
        if (packet_->duration <= 0) packet_->duration = 1;
        av_packet_rescale_ts(packet_, ectx->time_base, videoStream_->time_base);
        Check(av_interleaved_write_frame(octx_, packet_), "interleaved_write_frame");
        av_packet_unref(packet_);
    }
}

void Mp4ExportSink::SendHardwareFrame(int64_t pts,
                                      const std::function<void(void*, uint32_t)>& fill) {
    if (!hwFrames_) throw std::runtime_error("hardware frame send without hw frames pool");
    AVFrame* frame = av_frame_alloc();
    if (!frame) throw std::runtime_error("av_frame_alloc");
    const int ret = av_hwframe_get_buffer(hwFrames_->frames(), frame, 0);
    if (ret < 0) {
        av_frame_free(&frame);
        Check(ret, "hwframe_get_buffer");
    }
    try {
        const uint32_t slice = static_cast<uint32_t>(reinterpret_cast<uintptr_t>(frame->data[1]));
        fill(frame->data[0], slice);
        frame->pts = pts;
        encoder_->Send(frame);
    } catch (...) {
        av_frame_free(&frame);
        throw;
    }
    av_frame_free(&frame);
    Drain();
}

void Mp4ExportSink::SendSoftwareFrame(
    int64_t pts, const std::function<void(uint8_t*, int, uint8_t*, int)>& readNv12) {
    encoder_->SendComposited(readNv12, pts);
    Drain();
}

void Mp4ExportSink::FinishVideo() {
    encoder_->Send(nullptr);
    Drain();
}

void Mp4ExportSink::EncodeAudio(
    const std::array<std::vector<float>, kAudioEncodeChannels>& pcm) {
    audioEncoder_->Encode(pcm, octx_);
}

void Mp4ExportSink::WriteTrailer() {
    if (trailerWritten_) return;
    Check(av_write_trailer(octx_), "write_trailer");
    trailerWritten_ = true;
}

} // namespace windowrec
