#include "audio_loudness.h"

#include <cmath>
#include <cstdio>
#include <filesystem>
#include <mutex>
#include <stdexcept>
#include <string>
#include <unordered_map>

#include "audio_decode.h"
#include "validate.h"

namespace windowrec {
namespace {

constexpr double kKWeighting[2][5] = {
    {1.53512485958697, -2.69169618940638, 1.19839281085285, -1.69065929318241,
     0.73248077421585},
    {1.0, -2.0, 1.0, -1.99004745483398, 0.99007225036621},
};
constexpr size_t kLoudnessStep = 4800; // 100 ms at 48 kHz
constexpr double kLoudnessWindowSec = 60.0;
constexpr int kLoudnessMaxWindows = 24 * 60;

double Lufs(double power) { return -0.691 + 10.0 * std::log10(power); }

} // namespace

void LoudnessMeter::Push(const std::array<std::vector<float>, 2>& pcm) {
    const size_t len = pcm[0].size();
    for (size_t index = 0; index < len; ++index) {
        double energy = 0.0;
        for (int channel = 0; channel < 2; ++channel) {
            const float sample =
                index < pcm[channel].size() ? pcm[channel][index] : 0.0f;
            double x = static_cast<double>(sample);
            for (int stage = 0; stage < 2; ++stage) {
                const double* c = kKWeighting[stage];
                double* z = state_[channel][stage];
                const double y = c[0] * x + z[0];
                z[0] = c[1] * x - c[3] * y + z[1];
                z[1] = c[2] * x - c[4] * y;
                x = y;
            }
            energy += x * x;
        }
        partial_ += energy;
        ++partialLen_;
        if (partialLen_ == kLoudnessStep) {
            steps_.push_back(partial_ / static_cast<double>(kLoudnessStep));
            partial_ = 0.0;
            partialLen_ = 0;
        }
    }
}

std::optional<double> LoudnessMeter::Integrated() const {
    if (steps_.size() < 4) return std::nullopt;
    std::vector<double> audible;
    audible.reserve(steps_.size());
    for (size_t i = 0; i + 4 <= steps_.size(); ++i) {
        const double power = (steps_[i] + steps_[i + 1] + steps_[i + 2] + steps_[i + 3]) / 4.0;
        if (Lufs(power) > -70.0) audible.push_back(power);
    }
    if (audible.empty()) return std::nullopt;
    double sum = 0.0;
    for (double p : audible) sum += p;
    const double relativeGate = Lufs(sum / static_cast<double>(audible.size())) - 10.0;
    double gatedSum = 0.0;
    size_t gatedCount = 0;
    for (double p : audible) {
        if (Lufs(p) > relativeGate) {
            gatedSum += p;
            ++gatedCount;
        }
    }
    if (gatedCount == 0) return std::nullopt;
    return Lufs(gatedSum / static_cast<double>(gatedCount));
}

float LoudnessGainFor(std::optional<double> loudness) {
    if (!loudness) return 0.0f;
    return static_cast<float>(std::min(kLoudnessTargetLufs - *loudness, kLoudnessMaxBoostDb));
}

std::optional<double> MeasureFileLoudness(const std::string& path,
                                          const std::function<bool()>& isCancelled) {
    LoudnessMeter meter;
    for (int window = 0; window < kLoudnessMaxWindows; ++window) {
        if (isCancelled && isCancelled()) throw ExportCancelled();
        const double start = static_cast<double>(window) * kLoudnessWindowSec;
        auto decoded = DecodeClipAudioWindow(path, start, start + kLoudnessWindowSec, isCancelled);
        if (!decoded) return std::nullopt;
        meter.Push(decoded->pcm);
        if (!decoded->more) break;
    }
    return meter.Integrated();
}

float LoudnessGainDbCancellable(const std::string& path,
                                const std::function<bool()>& isCancelled) {
    if (isCancelled && isCancelled()) throw ExportCancelled();
    std::error_code ec;
    const auto size = std::filesystem::file_size(path, ec);
    if (ec) return 0.0f;
    const auto mtime = std::filesystem::last_write_time(path, ec);
    const std::string key = path + "|" + std::to_string(size) + "|" +
                            std::to_string(static_cast<long long>(mtime.time_since_epoch().count()));
    static std::mutex mutex;
    static std::unordered_map<std::string, float> cache;
    {
        std::lock_guard<std::mutex> lock(mutex);
        const auto found = cache.find(key);
        if (found != cache.end()) return found->second;
    }
    float gain = 0.0f;
    try {
        gain = LoudnessGainFor(MeasureFileLoudness(path, isCancelled));
    } catch (const ExportCancelled&) {
        throw;
    } catch (const std::exception& e) {
        fprintf(stderr, "[audio] loudness of %s not measured (%s); left as recorded\n",
                path.c_str(), e.what());
        gain = 0.0f;
    }
    {
        std::lock_guard<std::mutex> lock(mutex);
        cache[key] = gain;
    }
    return gain;
}

float LoudnessGainDb(const std::string& path) {
    return LoudnessGainDbCancellable(path, nullptr);
}

} // namespace windowrec
