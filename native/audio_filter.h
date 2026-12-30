#pragma once

#include <array>
#include <cstddef>
#include <optional>
#include <vector>

namespace windowrec {

constexpr int kAtempoSampleRate = 48000;
constexpr size_t kAtempoChannels = 2;

// Splits speed into atempo stages in [0.5, 100], capped at 8 stages; nullopt
// when the requested speed would need more stages.
std::optional<std::vector<double>> AtempoFactors(double speed);

// Stretches planar 48 kHz stereo PCM to targetSamples via an
// abuffer -> atempo... -> abuffersink flt-interleaved graph with silence
// priming, a drain-interleaved feed, and a second corrected pass when the
// first pass comes up short. Returns nullopt on any filter failure or if the
// output is still shorter than targetSamples (caller falls back to WSOLA).
std::optional<std::array<std::vector<float>, kAtempoChannels>> StretchPcmWithAtempo(
    const std::array<std::vector<float>, kAtempoChannels>& pcm, size_t targetSamples,
    double speed);

} // namespace windowrec
