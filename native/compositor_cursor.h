#pragma once

#include <array>

#include "compositor_draw.h"

namespace windowrec {

// Cursor placement (upright subset; tilted plane placement is ported separately).
struct CursorPlacement {
    bool tilted = false;
    float center[2] = {0.5f, 0.5f}; // upright output 0..1 centre

    std::array<float, 2> UprightCenter() const { return {center[0], center[1]}; }
};

// Sprite rect keeping the hotspot on the designated pixel.
void CursorSpriteDst(const float center[2], float w, float h, const float hotspot[2],
                     float dst[4]);

// Builds the mode-7 upright cursor sprite LayerCB; returns false for tilted
// placements (not handled by this slice).
bool CursorSpriteCB(const CursorPlacement& placement, const float spritePx[2],
                    const float hotspot[2], float alpha, const float clip[4],
                    const float renderPx[2], LayerCB& out);

// Draws a themed cursor sprite: image aspect preserved (pw/ph from sizePx),
// binds sprite at t2, hotspot placed on the placement centre. Returns dst rect
// through outDst when non-null.
bool DrawCursorSprite(ComposePass& pass, const CursorPlacement& placement, float sizePx,
                      float alpha, ID3D11ShaderResourceView* spriteSrv, uint32_t imageW,
                      uint32_t imageH, const float hotspot[2], const float clip[4], float renderW,
                      float renderH, float outDst[4]);

} // namespace windowrec
