#pragma once

#include <string>

namespace windowrec {

constexpr float kAnimationReferenceHeight = 1080.0f;
constexpr float kTextAnimationDurationMs = 700.0f;
constexpr float kTextExitDurationMs = 300.0f;

// Animation state after some elapsed time (mirrors Rust text_anim::TextAnimationState).
struct TextAnimationState {
    float opacity = 1.0f;
    float scale = 1.0f;
    float translateX = 0.0f;
    float translateY = 0.0f;
    float reveal = 1.0f;

    static TextAnimationState Idle() { return TextAnimationState{}; }
};

// Entrance/exit animation state at elapsedMs into an annotation whose total
// duration is regionMs. Unknown/absent animation returns Idle.
TextAnimationState TextAnimation(const std::string& animation, float elapsedMs, float regionMs);

// Base direction from first strong character (UAX #9 P2/P3); isolated runs are
// skipped and text without a strong character reveals left-to-right.
bool IsRtlText(const std::string& utf8);

// Horizontal typewriter reveal rectangles: dst = [x,y,w,h], src = UV endpoints
// [u0,v0,u1,v1]; LTR reveals left-to-right, RTL right-to-left.
void RevealQuad(float ax, float ay, float aw, float ah, float reveal, bool isRtl, float dst[4],
                float src[4]);

} // namespace windowrec
