#pragma once

#include <cstdint>
#include <optional>

#include "compositor_draw.h"

namespace windowrec {

// Block layout's fixed container clipping the screen (Rust ScreenMask).
struct ScreenMask {
    float rect[4] = {0, 0, 0, 0}; // normalised output x,y,w,h
    float radiusPx = 0;
    bool squareTop = false;
};

// Mode-12 mask fields for a tilted plane shadow: dst_prev = slot in px LOCAL to
// the shadow box (x0,y0,x1,y1), mb.w = slot corner radius; zeros when no mask.
void ShadowMaskFields(const ScreenMask* mask, const float originPx[2],
                      const float renderPx[2], float outRect[4], float* outRadius);

// Dropped shadow under an upright dst quad (normalised), sizePx, radius px,
// spread px, offset px and opacity. Draws mode 2 solid layer.
void DrawShadow(ComposePass& pass, const float dst[4], const float sizePx[2], float radius,
                float spread, const float offsetPx[2], float opacity, float renderW,
                float renderH);

// Shadow of a tilted screen: penumbra follows the projected quad (mode 12), not
// its bounding rect. corners are TL,TR,BR,BL in px relative to centerPx; radius
// is the plane's corner radius; mask clips to a block slot when present.
void DrawQuadShadow(ComposePass& pass, const float corners[4][2], const float centerPx[2],
                    float radius, const ScreenMask* mask, float spread, const float offsetPx[2],
                    float opacity, float renderW, float renderH);

// Math fallback cursor (dot+ring) centred on `center` (0..1 output), sizePx,
// opacity a, with clip rect in output space [x,y,w,h]; returns the dst rect.
void DrawCursorMath(ComposePass& pass, const float center[2], float sizePx, float alpha,
                    const float clip[4], float renderW, float renderH, float outDst[4]);

} // namespace windowrec
