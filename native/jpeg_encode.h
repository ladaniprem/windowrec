#pragma once

#include <cstdint>
#include <vector>

namespace windowrec {

// Encodes tightly packed RGBA8 (width/height must be even and > 0) into a JPEG
// frame using FFmpeg's MJPEG encoder. Throws std::runtime_error on failure.
std::vector<uint8_t> EncodeJpegRgba(const uint8_t* rgba, uint32_t width, uint32_t height);

} // namespace windowrec
