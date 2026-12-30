#pragma once

#include <cstdint>
#include <string>
#include <vector>

#include "compositor_images.h"

namespace windowrec {

// Decodes PNG/JPEG/etc from memory into RGBA8 pixels using Windows Imaging
// Component (format-converted to 32bpp BGRA then channel-swapped to RGBA).
// Throws std::runtime_error on decode failure.
RgbaPixels DecodeImageBytes(const uint8_t* bytes, size_t size);

// Decodes an image file from disk into RGBA8 pixels.
RgbaPixels DecodeImageFile(const std::string& path);

// load_image_srv's source rule: a base64 data URI decodes from memory, anything
// else is read from disk.
RgbaPixels LoadImagePixels(const std::string& pathOrDataUri);

} // namespace windowrec
