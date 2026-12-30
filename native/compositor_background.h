#pragma once

#include <cstdint>
#include <functional>
#include <string>
#include <vector>

#include "compositor_draw.h"
#include "compositor_images.h"

namespace windowrec {

constexpr float kWallpaperMotionPeriodS = 120.0f;

enum class WallpaperMotion { None, Drift, Aurora, Waves };

enum class BackgroundKind { None, Color, Gradient, Image };

struct Background {
    BackgroundKind kind = BackgroundKind::None;
    std::string color; // CSS color for Color backgrounds
    float angleDeg = 0.0f;
    std::vector<std::string> stops;
    std::vector<float> offsets;
    WallpaperMotion motion = WallpaperMotion::None;
    std::string imagePath;
};

// CSS hex (#rgb/#rrggbb) and rgb()/rgba() colours into RGBA 0..1; "transparent"
// is alpha 0. Returns false for unrecognised input.
bool ParseHex(const std::string& s, float out[4]);

// Animated background slots for modes 5/6: fx.zw = (wrapped programme time,
// motion index 1/2/3), mb.x = aspect; zeros for still/unknown motion.
void WallpaperMotionSlots(WallpaperMotion motion, float programmeT, float aspect,
                          float outAnim[2], float outMb[4]);

// Mode-5 linear gradient layer with up to four knots [r,g,b,position] in
// color, src_prev, dst_prev and src order; translucent stops premultiplied,
// offsets clamped monotonic, reduced by lowest interpolation miss, padded with
// the last knot.
LayerCB GradientLayer(const std::vector<std::string>& stops, const std::vector<float>& offsets,
                      const float fallback[4]);

// draw_webcam_bg: paints the custom webcam background inside a rounded webcam
// bubble (solid, gradient or cover-fit image with black fallback on load error).
void DrawWebcamBackground(ComposePass& pass, const Background* bg, const float dst[4],
                          const float quadPx[2], float radiusPx, ID3D11Device* device,
                          ImageCache* imageCache,
                          const std::function<RgbaPixels(const std::string&)>& loadImage);

} // namespace windowrec
