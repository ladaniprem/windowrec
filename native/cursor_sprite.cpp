#include "cursor_sprite.h"

#include <algorithm>
#include <cmath>

namespace windowrec {
namespace {

struct Point {
    float x;
    float y;
};

bool InsidePolygon(const Point* pts, size_t count, float x, float y) {
    bool inside = false;
    for (size_t i = 0, j = count - 1; i < count; j = i++) {
        const float xi = pts[i].x, yi = pts[i].y;
        const float xj = pts[j].x, yj = pts[j].y;
        const bool intersect =
            ((yi > y) != (yj > y)) &&
            (x < (xj - xi) * (y - yi) / (yj - yi + 1e-9f) + xi);
        if (intersect) inside = !inside;
    }
    return inside;
}

} // namespace

std::vector<uint8_t> MakeArrowCursorSprite(uint32_t* width, uint32_t* height, float hotspot[2]) {
    constexpr uint32_t kSize = 32;
    static const Point kShape[] = {
        {3.0f, 2.0f},   {3.0f, 25.0f}, {9.0f, 20.0f}, {13.0f, 29.0f},
        {17.0f, 27.0f}, {13.0f, 18.0f}, {21.0f, 18.0f},
    };
    constexpr size_t kCount = sizeof(kShape) / sizeof(kShape[0]);
    std::vector<uint8_t> pixels(static_cast<size_t>(kSize) * kSize * 4, 0);
    for (uint32_t y = 0; y < kSize; ++y) {
        for (uint32_t x = 0; x < kSize; ++x) {
            const float px = static_cast<float>(x) + 0.5f;
            const float py = static_cast<float>(y) + 0.5f;
            if (!InsidePolygon(kShape, kCount, px, py)) continue;
            bool border = false;
            for (int dy = -1; dy <= 1 && !border; ++dy) {
                for (int dx = -1; dx <= 1; ++dx) {
                    const float nx = static_cast<float>(x + dx) + 0.5f;
                    const float ny = static_cast<float>(y + dy) + 0.5f;
                    if (!InsidePolygon(kShape, kCount, nx, ny)) {
                        border = true;
                        break;
                    }
                }
            }
            const size_t at = (static_cast<size_t>(y) * kSize + x) * 4;
            const uint8_t value = border ? 16 : 250;
            pixels[at] = value;
            pixels[at + 1] = value;
            pixels[at + 2] = value;
            pixels[at + 3] = 255;
        }
    }
    if (width) *width = kSize;
    if (height) *height = kSize;
    if (hotspot) {
        hotspot[0] = 0.12f;
        hotspot[1] = 0.10f;
    }
    return pixels;
}

} // namespace windowrec
