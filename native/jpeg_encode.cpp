#include "jpeg_encode.h"

#include <cstring>
#include <memory>
#include <stdexcept>
#include <string>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavutil/error.h>
#include <libavutil/frame.h>
#include <libswscale/swscale.h>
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

} // namespace

std::vector<uint8_t> EncodeJpegRgba(const uint8_t* rgba, uint32_t width, uint32_t height) {
    if (!rgba || width == 0 || height == 0 || (width & 1) || (height & 1)) {
        throw std::runtime_error("EncodeJpegRgba: even positive dimensions and pixels required");
    }
    const AVCodec* codec = avcodec_find_encoder(AV_CODEC_ID_MJPEG);
    if (!codec) throw std::runtime_error("EncodeJpegRgba: MJPEG encoder not available");
    AVCodecContext* ctx = avcodec_alloc_context3(codec);
    if (!ctx) throw std::runtime_error("EncodeJpegRgba: avcodec_alloc_context3 failed");
    struct CtxGuard {
        AVCodecContext* c;
        ~CtxGuard() { avcodec_free_context(&c); }
    } ctxGuard{ctx};
    ctx->width = static_cast<int>(width);
    ctx->height = static_cast<int>(height);
    ctx->pix_fmt = AV_PIX_FMT_YUVJ420P;
    ctx->time_base = AVRational{1, 25};
    ctx->flags |= AV_CODEC_FLAG_QSCALE;
    ctx->global_quality = 3 * 118;
    Check(avcodec_open2(ctx, codec, nullptr), "mjpeg avcodec_open2");

    AVFrame* frame = av_frame_alloc();
    if (!frame) throw std::runtime_error("EncodeJpegRgba: av_frame_alloc failed");
    struct FrameGuard {
        AVFrame* f;
        ~FrameGuard() { av_frame_free(&f); }
    } frameGuard{frame};
    frame->format = ctx->pix_fmt;
    frame->width = ctx->width;
    frame->height = ctx->height;
    Check(av_frame_get_buffer(frame, 32), "mjpeg av_frame_get_buffer");
    Check(av_frame_make_writable(frame), "mjpeg av_frame_make_writable");

    SwsContext* sws = sws_getContext(static_cast<int>(width), static_cast<int>(height),
                                     AV_PIX_FMT_RGBA, static_cast<int>(width),
                                     static_cast<int>(height), AV_PIX_FMT_YUVJ420P, SWS_BILINEAR,
                                     nullptr, nullptr, nullptr);
    if (!sws) throw std::runtime_error("EncodeJpegRgba: sws_getContext failed");
    struct SwsGuard {
        SwsContext* s;
        ~SwsGuard() { sws_freeContext(s); }
    } swsGuard{sws};
    const uint8_t* srcData[4] = {rgba, nullptr, nullptr, nullptr};
    int srcStride[4] = {static_cast<int>(width * 4), 0, 0, 0};
    sws_scale(sws, srcData, srcStride, 0, static_cast<int>(height), frame->data, frame->linesize);
    frame->pts = 0;
    frame->quality = 3 * 118;

    Check(avcodec_send_frame(ctx, frame), "mjpeg send_frame");
    AVPacket* pkt = av_packet_alloc();
    if (!pkt) throw std::runtime_error("EncodeJpegRgba: av_packet_alloc failed");
    struct PacketGuard {
        AVPacket* p;
        ~PacketGuard() { av_packet_free(&p); }
    } packetGuard{pkt};
    std::vector<uint8_t> out;
    while (true) {
        const int ret = avcodec_receive_packet(ctx, pkt);
        if (ret == AVERROR(EAGAIN) || ret == AVERROR_EOF) break;
        Check(ret, "mjpeg receive_packet");
        out.insert(out.end(), pkt->data, pkt->data + pkt->size);
        av_packet_unref(pkt);
    }
    if (out.empty()) throw std::runtime_error("EncodeJpegRgba: encoder returned no packet");
    return out;
}

} // namespace windowrec
