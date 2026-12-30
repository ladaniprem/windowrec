#pragma once

#include <array>
#include <cstdint>
#include <functional>
#include <memory>
#include <string>
#include <vector>

#include "video_encoder.h"
#include "aac_encoder.h"

struct AVFormatContext;
struct AVIOContext;
struct AVStream;
struct AVPacket;

namespace windowrec {

// MP4 export sink: owns the video encoder, AAC audio encoder, output context,
// interleaved writer and trailer. Frames are either hardware D3D11 surfaces
// filled by callback (zero-copy) or software YUV frames read by callback.
class Mp4ExportSink {
public:
    Mp4ExportSink(ExportCodec codec, uint32_t width, uint32_t height, int fps, int64_t bitRate,
                  const std::string& outputPath, EncoderHwFrames* hwFrames);
    ~Mp4ExportSink();
    Mp4ExportSink(const Mp4ExportSink&) = delete;
    Mp4ExportSink& operator=(const Mp4ExportSink&) = delete;

    // Allocates a hardware NV12 frame from `hwFrames`, asks `fill` to render the
    // composed NV12 into its texture subresource (data0 pointer, slice), sends
    // it, and drains encoded packets to the muxer.
    void SendHardwareFrame(int64_t pts, const std::function<void(void*, uint32_t)>& fill);

    // Software path: callback fills the encoder's landing NV12 planes (Y/UV
    // pointers and linesizes), sends, and drains.
    void SendSoftwareFrame(
        int64_t pts, const std::function<void(uint8_t*, int, uint8_t*, int)>& readNv12);

    // Flushes the video encoder and drains remaining packets.
    void FinishVideo();

    // Encodes final assembled 48 kHz stereo PCM into the AAC stream.
    void EncodeAudio(const std::array<std::vector<float>, kAudioEncodeChannels>& pcm);

    // Writes the MP4 trailer (moov/cues). Call once after video/audio are done.
    void WriteTrailer();

    const std::string& encoderName() const;
    bool zeroCopy() const;

private:
    void Drain();
    void Cleanup();

    std::unique_ptr<VideoEncoder> encoder_;
    std::unique_ptr<AacEncoder> audioEncoder_;
    AVFormatContext* octx_ = nullptr;
    AVIOContext* pb_ = nullptr;
    AVStream* videoStream_ = nullptr;
    AVPacket* packet_ = nullptr;
    EncoderHwFrames* hwFrames_ = nullptr;
    bool trailerWritten_ = false;
};

} // namespace windowrec
