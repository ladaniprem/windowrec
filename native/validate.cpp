#include "validate.h"

#include <string>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/error.h>
#include <libavutil/frame.h>
}

namespace windowrec {
namespace {

std::string AvErrorText(int code) {
    char buf[AV_ERROR_MAX_STRING_SIZE] = {0};
    av_strerror(code, buf, sizeof(buf));
    return std::string(buf) + " (" + std::to_string(code) + ")";
}

void Check(int ret, const char* what) {
    if (ret < 0) throw std::runtime_error(std::string(what) + ": " + AvErrorText(ret));
}

void CheckCancelled(const std::function<bool()>& isCancelled) {
    if (isCancelled && isCancelled()) throw ExportCancelled();
}

// Owns every FFmpeg allocation so validation closes the file before publication
// or cleanup, including on cancellation/error paths (Rust VideoValidation drop).
struct VideoValidation {
    AVFormatContext* input = nullptr;
    AVCodecContext* decoder = nullptr;
    AVPacket* packet = nullptr;
    AVFrame* frame = nullptr;

    ~VideoValidation() {
        if (frame) av_frame_free(&frame);
        if (packet) av_packet_free(&packet);
        if (decoder) avcodec_free_context(&decoder);
        if (input) avformat_close_input(&input);
    }
};

} // namespace

uint64_t DecodeDisplayableVideoFrames(const std::string& path, bool firstOnly,
                                      const std::function<bool()>& isCancelled) {
    CheckCancelled(isCancelled);
    VideoValidation v;

    Check(avformat_open_input(&v.input, path.c_str(), nullptr, nullptr), "open exported video");
    Check(avformat_find_stream_info(v.input, nullptr), "read exported video streams");
    const int index = av_find_best_stream(v.input, AVMEDIA_TYPE_VIDEO, -1, -1, nullptr, 0);
    Check(index, "find exported video stream");
    AVStream* stream = v.input->streams[index];
    if (!stream || !stream->codecpar) {
        throw std::runtime_error("find exported video stream: missing stream parameters");
    }
    AVCodecParameters* params = stream->codecpar;
    const AVCodec* codec = avcodec_find_decoder(params->codec_id);
    if (!codec) {
        throw std::runtime_error("No decoder is available for the exported video.");
    }
    v.decoder = avcodec_alloc_context3(codec);
    v.packet = av_packet_alloc();
    v.frame = av_frame_alloc();
    if (!v.decoder || !v.packet || !v.frame) {
        throw std::runtime_error("Could not allocate exported video validation buffers.");
    }
    Check(avcodec_parameters_to_context(v.decoder, params), "configure exported video decoder");
    Check(avcodec_open2(v.decoder, codec, nullptr), "open exported video decoder");

    bool draining = false;
    uint64_t frames = 0;
    while (true) {
        CheckCancelled(isCancelled);
        const int received = avcodec_receive_frame(v.decoder, v.frame);
        if (received >= 0) {
            const bool displayable = (v.frame->flags & AV_FRAME_FLAG_DISCARD) == 0 &&
                                     v.frame->width > 0 && v.frame->height > 0;
            av_frame_unref(v.frame);
            if (displayable) {
                ++frames;
                if (firstOnly) return frames;
            }
            continue;
        }
        if (received == AVERROR_EOF || (draining && received == AVERROR(EAGAIN))) {
            if (frames > 0) return frames;
            throw std::runtime_error(
                "The exported video has no decodable displayable frames. The destination has not "
                "been replaced.");
        }
        const int recvErr = (received == AVERROR(EAGAIN)) ? 0 : received;
        Check(recvErr, "decode exported video frame");

        const int read = av_read_frame(v.input, v.packet);
        if (read == AVERROR_EOF) {
            Check(avcodec_send_packet(v.decoder, nullptr), "flush exported video decoder");
            draining = true;
        } else {
            Check(read, "read exported video packet");
            int sent = 0;
            if (v.packet->stream_index == index) {
                sent = avcodec_send_packet(v.decoder, v.packet);
            }
            av_packet_unref(v.packet);
            Check(sent, "send exported video packet");
        }
    }
}

void ValidateExportedVideoFrame(const std::string& path,
                                const std::function<bool()>& isCancelled) {
    (void)DecodeDisplayableVideoFrames(path, true, isCancelled);
}

} // namespace windowrec
