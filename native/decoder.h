#pragma once

#include <cstdint>
#include <memory>
#include <optional>
#include <string>

#include "cpu_frames.h"
#include "d3d_windows.h"

struct AVBufferRef;
struct AVCodecContext;
struct AVFormatContext;
struct AVFrame;
struct AVPacket;

namespace windowrec {

// Frame count bound for the export progress bar: stream nb_frames if present,
// else round(duration * avg_frame_rate), else 360 fixture fallback.
uint64_t ProbeFrameCount(const std::string& path);

// Owning handle for an independent decoded AVFrame clone.
class OwnedFrame {
public:
    OwnedFrame() = default;
    explicit OwnedFrame(AVFrame* frame) : frame_(frame) {}
    ~OwnedFrame();
    OwnedFrame(const OwnedFrame&) = delete;
    OwnedFrame& operator=(const OwnedFrame&) = delete;
    OwnedFrame(OwnedFrame&& other) noexcept;
    OwnedFrame& operator=(OwnedFrame&& other) noexcept;
    AVFrame* get() const { return frame_; }

private:
    AVFrame* frame_ = nullptr;
};

// decode_frame_n harness: decodes the nth displayable H.264 D3D11VA frame on
// the compositor device and returns an independent clone. Throws on unsupported
// codec, missing frame, or a non-D3D11 surface.
OwnedFrame DecodeFrameN(const std::string& path, const Gpu& gpu, uint32_t n);

struct NextFrameTime {
    enum class Kind { At, Unknown, Eof };
    Kind kind = Kind::Eof;
    double seconds = 0.0;

    static NextFrameTime At(double sec) { return {Kind::At, sec}; }
    static NextFrameTime Unknown() { return {Kind::Unknown, 0.0}; }
    static NextFrameTime Eof() { return {Kind::Eof, 0.0}; }
};

// FFmpeg clip decoder on the compositor's GPU: D3D11VA for 8-bit 4:2:0 H.264,
// software CpuFrames for everything else and for the CPU backend. Mirrors
// pipeline_windows::Decoder's open/seek/peek/commit/present contract.
class Decoder {
public:
    // Opens `path` against `gpu`. Throws std::runtime_error on failure.
    static std::unique_ptr<Decoder> Open(const std::string& path, const Gpu& gpu);

    ~Decoder();
    Decoder(const Decoder&) = delete;
    Decoder& operator=(const Decoder&) = delete;

    // Current presentable frame (D3D11 texture for hardware, NV12 upload for
    // CPU), or nullptr when no frame with data exists.
    AVFrame* CurFrame() const;

    // Seeks back to the first keyframe (t=0) and flushes the codec.
    void Rewind();

    // Seeks to `seconds` and decodes forward. Fast path reuses the current
    // frame/forward decode within SEEK_FORWARD_MAX_SEC; otherwise indexed seek.
    AVFrame* SeekTo(double seconds);
    // Seeks to the keyframe at `seconds` (raw time base) and returns the next
    // decoded frame.
    AVFrame* SeekKeyframe(double seconds, double timebase);
    // Like SeekTo, but a target past the last frame lands on that last frame.
    AVFrame* SeekToOrLast(double seconds);

    double CurTimeSec() const;
    double Fps() const;
    std::optional<double> AvailableDurationSec() const;
    std::optional<double> VideoStreamDurationSec() const;

    // Next decoded frame (nullptr at EOF). Promotes a pending peek when present.
    AVFrame* Next();

    // Decodes the next frame without committing it and reports its timestamp.
    NextFrameTime PeekNextTimeSec();
    // Promotes the peeked frame to current and presents it.
    AVFrame* CommitPeek();

private:
    Decoder() = default;

    bool ReceiveInto(AVFrame* into);
    AVFrame* Present();
    double TbSec() const;

    AVFormatContext* fmt_ = nullptr;
    AVCodecContext* dctx_ = nullptr;
    AVBufferRef* hwdev_ = nullptr;
    int vidx_ = -1;
    AVPacket* pkt_ = nullptr;
    AVFrame* frame_ = nullptr;
    AVFrame* peekFrame_ = nullptr;
    bool hasPeek_ = false;
    bool sentEof_ = false;
    bool hasCurPts_ = false;
    int64_t curPts_ = 0;
    std::unique_ptr<CpuFrames> cpu_;
};

} // namespace windowrec
