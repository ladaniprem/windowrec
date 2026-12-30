#pragma once

#include <cstdint>
#include <functional>
#include <memory>
#include <string>
#include <vector>

struct AVBufferRef;
struct AVCodecContext;
struct AVFrame;

namespace windowrec {

struct Gpu;

// D3D11VA encoder hw device + NV12 frames pool (BIND_DECODER|BIND_SHADER_RESOURCE),
// owned with RAII; passed to VideoEncoder::Open for zero-copy hardware encodes.
class EncoderHwFrames {
public:
    static EncoderHwFrames Create(const Gpu& gpu, int width, int height);
    ~EncoderHwFrames();
    EncoderHwFrames(const EncoderHwFrames&) = delete;
    EncoderHwFrames& operator=(const EncoderHwFrames&) = delete;
    EncoderHwFrames(EncoderHwFrames&& other) noexcept;
    EncoderHwFrames& operator=(EncoderHwFrames&& other) noexcept;

    AVBufferRef* hwdev() const { return hwdev_; }
    AVBufferRef* frames() const { return frames_; }
    bool valid() const { return hwdev_ != nullptr && frames_ != nullptr; }

private:
    EncoderHwFrames() = default;
    AVBufferRef* hwdev_ = nullptr;
    AVBufferRef* frames_ = nullptr;
};

enum class ExportCodec {
    H264,
    H265,
};

// Video encoder chosen for the run plus what it needs to be fed. Frames from
// the GPU compositor stay D3D11 zero-copy when the winning candidate accepts
// AV_PIX_FMT_D3D11; otherwise Send() downloads/converts to system frames here.
class VideoEncoder {
public:
    static std::unique_ptr<VideoEncoder> Open(ExportCodec codec, int width, int height, int fps,
                                              int64_t bitRate, AVBufferRef* hwFrames);

    ~VideoEncoder();
    VideoEncoder(const VideoEncoder&) = delete;
    VideoEncoder& operator=(const VideoEncoder&) = delete;

    // Sends a compositor D3D11 frame (or nullptr to flush). For system-frame
    // encoders, transfers hw frame -> sw frame (with NV12 -> YUV420P when the
    // encoder wants planar) before sending.
    void Send(AVFrame* frame);

    // CPU backend path: no D3D11 pool, so the compositor fills the system NV12
    // landing buffer directly through the callback (data[0], linesize[0],
    // data[1], linesize[1]), then the encoder converts/sends with `pts`.
    void SendComposited(
        const std::function<void(uint8_t*, int, uint8_t*, int)>& readNv12, int64_t pts);

    bool zeroCopy() const { return sw_ == nullptr; }
    const std::string& name() const { return name_; }
    AVCodecContext* context() const { return ctx_; }

private:
    struct EncoderCandidate {
        const char* name;
        int pixFmt;
    };

    VideoEncoder() = default;

    static std::vector<EncoderCandidate> Candidates(ExportCodec codec, bool softwareFrames);
    static std::unique_ptr<VideoEncoder> TryOpen(const EncoderCandidate& candidate, int width,
                                                 int height, int fps, int64_t bitRate,
                                                 AVBufferRef* hwFrames);

    AVCodecContext* ctx_ = nullptr;
    AVFrame* sw_ = nullptr;
    AVFrame* nv12_ = nullptr;
    int width_ = 0;
    int height_ = 0;
    std::string name_;
};

} // namespace windowrec
