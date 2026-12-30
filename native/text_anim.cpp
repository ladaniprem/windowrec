#include "text_anim.h"

#include <algorithm>
#include <cmath>
#include <cstdint>

namespace windowrec {
namespace {

float Clamp01(float v) { return std::clamp(v, 0.0f, 1.0f); }

float EaseOutCubic(float v) {
    const float t = Clamp01(v);
    const float u = 1.0f - t;
    return 1.0f - u * u * u;
}

float EaseOutBack(float v) {
    const float t = Clamp01(v);
    constexpr float c1 = 1.70158f;
    constexpr float c3 = c1 + 1.0f;
    const float u = t - 1.0f;
    return 1.0f + c3 * u * u * u + c1 * u * u;
}

float Ramp(float t, float length) { return length > 0.0f ? Clamp01(t / length) : 1.0f; }

std::u32string DecodeUtf8(const std::string& s) {
    std::u32string out;
    size_t i = 0;
    while (i < s.size()) {
        const uint8_t c = static_cast<uint8_t>(s[i]);
        uint32_t cp = 0;
        size_t len = 1;
        if (c < 0x80) {
            cp = c;
        } else if ((c & 0xE0) == 0xC0) {
            cp = c & 0x1F;
            len = 2;
        } else if ((c & 0xF0) == 0xE0) {
            cp = c & 0x0F;
            len = 3;
        } else if ((c & 0xF8) == 0xF0) {
            cp = c & 0x07;
            len = 4;
        } else {
            ++i;
            continue;
        }
        if (i + len > s.size()) break;
        for (size_t k = 1; k < len; ++k) cp = (cp << 6) | (static_cast<uint8_t>(s[i + k]) & 0x3F);
        out.push_back(cp);
        i += len;
    }
    return out;
}

bool IsSkipped(uint32_t r) {
    return r == 0xFEFF || (r >= 0x200B && r <= 0x200F) || (r >= 0x202A && r <= 0x202E) ||
           (r >= 0x2060 && r <= 0x206F);
}

bool IsRtlStrong(uint32_t r) {
    if ((r >= 0x0590 && r <= 0x05FF) || (r >= 0x0600 && r <= 0x06FF)) return true;
    return (r >= 0x0700 && r <= 0x074F) || (r >= 0x0780 && r <= 0x07BF) ||
           (r >= 0x07C0 && r <= 0x07FF) || (r >= 0x1E900 && r <= 0x1E95F);
}

bool IsAsciiLetter(uint32_t r) { return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z'); }

} // namespace

TextAnimationState TextAnimation(const std::string& animation, float elapsedMs, float regionMs) {
    std::string name = animation.empty() ? "none" : animation;
    if (name == "none") return TextAnimationState::Idle();
    if (regionMs < 0.0f) regionMs = 0.0f;
    const float clampedElapsed = std::max(elapsedMs, 0.0f);
    float progress = 0.0f;
    if (name == "pulse") {
        progress = Ramp(clampedElapsed, kTextAnimationDurationMs);
    } else {
        const float share =
            std::min(regionMs / (kTextAnimationDurationMs + kTextExitDurationMs), 1.0f);
        const float enter = Ramp(clampedElapsed, kTextAnimationDurationMs * share);
        const float exit = Ramp(regionMs - elapsedMs, kTextExitDurationMs * share);
        progress = std::min(enter, exit);
    }
    const float eased = EaseOutCubic(progress);
    TextAnimationState idle = TextAnimationState::Idle();
    if (name == "fade") {
        idle.opacity = eased;
    } else if (name == "rise") {
        idle.opacity = eased;
        idle.translateY = (1.0f - eased) * 18.0f;
    } else if (name == "pop") {
        idle.opacity = eased;
        idle.scale = std::max(EaseOutBack(progress), 0.72f);
    } else if (name == "slide-left") {
        idle.opacity = eased;
        idle.translateX = (1.0f - eased) * -28.0f;
    } else if (name == "typewriter") {
        idle.reveal = progress;
    } else if (name == "pulse") {
        idle.scale = 1.0f + std::sin(progress * 3.14159265358979323846f) * 0.06f;
    } else {
        return TextAnimationState::Idle();
    }
    return idle;
}

bool IsRtlText(const std::string& utf8) {
    const std::u32string runes = DecodeUtf8(utf8);
    for (size_t i = 0; i < runes.size(); ++i) {
        const uint32_t r = runes[i];
        // Skip isolated runs: LRI/RLI/FSI up to their matching PDI.
        if (r == 0x2066 || r == 0x2067 || r == 0x2068) {
            int depth = 1;
            while (++i < runes.size() && depth > 0) {
                if (runes[i] == 0x2066 || runes[i] == 0x2067 || runes[i] == 0x2068)
                    ++depth;
                else if (runes[i] == 0x2069)
                    --depth;
            }
            continue;
        }
        if (IsSkipped(r)) continue;
        if (IsRtlStrong(r)) return true;
        if (IsAsciiLetter(r)) return false;
        // Non-ASCII digits outside the Arabic-Indic blocks have bidi class L.
        if (r >= '0' && r <= '9') continue;
        if ((r >= 0x0660 && r <= 0x0669) || (r >= 0x06F0 && r <= 0x06F9)) continue;
        if (r >= 0x30 && r <= 0x39) continue;
        if (r >= 0x00C0 && !(r >= 0x2000 && r <= 0x2BFF)) return false;
    }
    return false;
}

void RevealQuad(float ax, float ay, float aw, float ah, float reveal, bool isRtl, float dst[4],
                float src[4]) {
    const float r = Clamp01(reveal);
    if (isRtl && r < 1.0f) {
        const float offset = 1.0f - r;
        dst[0] = ax + aw * offset;
        dst[1] = ay;
        dst[2] = aw * r;
        dst[3] = ah;
        src[0] = offset;
        src[1] = 0.0f;
        src[2] = 1.0f;
        src[3] = 1.0f;
        return;
    }
    dst[0] = ax;
    dst[1] = ay;
    dst[2] = aw * r;
    dst[3] = ah;
    src[0] = 0.0f;
    src[1] = 0.0f;
    src[2] = r;
    src[3] = 1.0f;
}

} // namespace windowrec
