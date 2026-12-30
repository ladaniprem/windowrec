#pragma once

#include <array>
#include <cstdint>
#include <vector>

struct AVFormatContext;
struct AVCodecContext;
struct AVStream;
struct AVPacket;

namespace windowrec {

constexpr int kAudioEncodeSampleRate = 48000;
constexpr int kAudioEncodeChannels = 2;
constexpr int64_t kAudioEncodeBitrate = 256000;

// AAC-LC encoder attached to an muxer before its header is written. Packets go
// through the same av_interleaved_write_frame interleaver as the video; pts stay
// in sample units until rescaled to the stream.
class AacEncoder {
public:
    // Finds the "aac" encoder, configures f32 planar 48 kHz stereo at 256 kb/s,
    // adds a stream to `output`, and copies codec parameters/timestamps. Throws
    // std::runtime_error on failure.
    explicit AacEncoder(AVFormatContext* output);

    ~AacEncoder();
    AacEncoder(const AacEncoder&) = delete;
    AacEncoder& operator=(const AacEncoder&) = delete;

    // Encodes planar f32 stereo into frames of encoder->frame_size (1024
    // fallback), padding the final partial frame, flushes at the end, and writes
    // every packet to `output`.
    void Encode(const std::array<std::vector<float>, kAudioEncodeChannels>& pcm,
                AVFormatContext* output);

private:
    void Drain(AVFormatContext* output);

    AVCodecContext* context_ = nullptr;
    AVStream* stream_ = nullptr;
    AVPacket* packet_ = nullptr;
};

} // namespace windowrec
