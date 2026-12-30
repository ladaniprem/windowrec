#include "compositor_cursor.h"

#include <algorithm>
#include <cstring>

namespace windowrec {

void CursorSpriteDst(const float center[2], float w, float h, const float hotspot[2],
                     float dst[4]) {
    dst[0] = center[0] - w * hotspot[0];
    dst[1] = center[1] - h * hotspot[1];
    dst[2] = w;
    dst[3] = h;
}

bool CursorSpriteCB(const CursorPlacement& placement, const float spritePx[2],
                    const float hotspot[2], float alpha, const float clip[4],
                    const float renderPx[2], LayerCB& out) {
    if (placement.tilted) return false;
    const float pw = spritePx[0];
    const float ph = spritePx[1];
    const float rw = renderPx[0];
    const float rh = renderPx[1];
    out = LayerCB{};
    CursorSpriteDst(placement.center, pw / rw, ph / rh, hotspot, out.dst);
    out.src[0] = 0.0f;
    out.src[1] = 0.0f;
    out.src[2] = 1.0f;
    out.src[3] = 1.0f;
    out.mode = 7.0f;
    out.color[0] = 1.0f;
    out.color[1] = 1.0f;
    out.color[2] = 1.0f;
    out.color[3] = alpha;
    std::memcpy(out.fx, clip, sizeof(out.fx));
    return true;
}

bool DrawCursorSprite(ComposePass& pass, const CursorPlacement& placement, float sizePx,
                      float alpha, ID3D11ShaderResourceView* spriteSrv, uint32_t imageW,
                      uint32_t imageH, const float hotspot[2], const float clip[4], float renderW,
                      float renderH, float outDst[4]) {
    if (imageW == 0 || imageH == 0) return false;
    const float ar = static_cast<float>(imageW) / static_cast<float>(imageH);
    const float pw = ar >= 1.0f ? sizePx : sizePx * ar;
    const float ph = ar >= 1.0f ? sizePx / ar : sizePx;
    const float spritePx[2] = {pw, ph};
    const float renderPx[2] = {renderW, renderH};
    LayerCB cb;
    if (!CursorSpriteCB(placement, spritePx, hotspot, alpha, clip, renderPx, cb)) return false;
    ID3D11ShaderResourceView* srvs[1] = {spriteSrv};
    pass.ctx->PSSetShaderResources(2, 1, srvs);
    DrawLayer(pass, cb);
    if (outDst) std::memcpy(outDst, cb.dst, sizeof(cb.dst));
    return true;
}

} // namespace windowrec
