#pragma once

#include <array>
#include <cstdint>
#include <functional>
#include <optional>
#include <string>
#include <vector>

#include "validate.h"

namespace windowrec {

constexpr int kAudioOutputSampleRate = 48000;
constexpr size_t kAudioOutputChannels = 2;

// Planar f32 stereo at 48 kHz for the requested [sourceStartSec, sourceEndSec)
// window; `more` is true when a track had a frame at/past sourceEndSec (there
// is audio past the window).
struct AudioWindowResult {
    std::array<std::vector<float>, kAudioOutputChannels> pcm;
    bool more = false;
};

// Decodes every decodable audio stream in `path`, seeks to sourceStartSec on the
// first track, resamples to 48 kHz f32 planar stereo (SWR) with flush at EOF,
// then trims (single track) or aligns+mixes all tracks into one window. Returns
// nullopt when there are no audio streams; throws std::runtime_error on
// I/O/decode/resample failures and ExportCancelled when isCancelled fires.
std::optional<AudioWindowResult> DecodeClipAudioWindow(
    const std::string& path, double sourceStartSec, double sourceEndSec,
    const std::function<bool()>& isCancelled = nullptr);

} // namespace windowrec
