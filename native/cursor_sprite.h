#pragma once

#include <cstdint>
#include <vector>

namespace windowrec {

// Procedural arrow cursor sprite (RGBA8, straight alpha) and its hotspot as
// fractions of the sprite, used when no themed sprite path is supplied.
std::vector<uint8_t> MakeArrowCursorSprite(uint32_t* width, uint32_t* height, float hotspot[2]);

} // namespace windowrec
