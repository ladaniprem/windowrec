#pragma once

#include <array>
#include <cstdint>
#include <functional>
#include <optional>
#include <string>
#include <vector>

namespace windowrec {

constexpr double kLoudnessTargetLufs = -16.0;
constexpr double kLoudnessMaxBoostDb = 12.0;

// ITU-R BS.1770-4 integrated loudness, gated per EBU R128 (-70 LUFS absolute,
// -10 LU relative). Fed in windows; keeps only one number per 100 ms step.
class LoudnessMeter {
public:
    void Push(const std::array<std::vector<float>, 2>& pcm);
    // LUFS, or nullopt when no 400 ms block clears the absolute gate.
    std::optional<double> Integrated() const;

private:
    double state_[2][2][2] = {};
    std::vector<double> steps_;
    double partial_ = 0.0;
    size_t partialLen_ = 0;
};

// Target gain to bring measured loudness to -16 LUFS, capped at +12 dB; silence
// maps to 0.
float LoudnessGainFor(std::optional<double> loudness);

// Integrated loudness of every audio track in `path`, mixed like the export
// (`DecodeClipAudioWindow`) over the whole file in 60 s windows. nullopt when no
// audio or only silence. Throws on decode errors.
std::optional<double> MeasureFileLoudness(const std::string& path,
                                          const std::function<bool()>& isCancelled = nullptr);

// Loudness-normalisation gain in dB for one voice source. Cached per process by
// path + size + modification time; unreadable/silent files measure as 0 dB.
float LoudnessGainDb(const std::string& path);
float LoudnessGainDbCancellable(const std::string& path,
                                const std::function<bool()>& isCancelled);

} // namespace windowrec
