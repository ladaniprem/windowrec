#include "compositor_shadows.h"

#include <algorithm>
#include <cstring>
#include <limits>

namespace windowrec {

void ShadowMaskFields(const ScreenMask* mask, const float originPx[2], const float renderPx[2],
                      float outRect[4], float* outRadius) {
    if (!mask) {
        outRect[0] = outRect[1] = outRect[2] = outRect[3] = 0.0f;
        if (outRadius) *outRadius = 0.0f;
        return;
    }
    const float x = mask->rect[0];
    const float y = mask->rect[1];
    const float w = mask->rect[2];
    const float h = mask->rect[3];
    const float x0 = x * renderPx[0] - originPx[0];
    const float y0 = y * renderPx[1] - originPx[1];
    outRect[0] = x0;
    outRect[1] = y0;
    outRect[2] = x0 + w * renderPx[0];
    outRect[3] = y0 + h * renderPx[1];
    if (outRadius) *outRadius = mask->radiusPx;
}

void DrawShadow(ComposePass& pass, const float dst[4], const float sizePx[2], float radius,
                float spread, const float offsetPx[2], float opacity, float renderW,
                float renderH) {
    const float sx = spread / renderW;
    const float sy = spread / renderH;
    const float ox = offsetPx[0] / renderW;
    const float oy = offsetPx[1] / renderH;
    LayerCB cb = {};
    cb.dst[0] = dst[0] - sx + ox;
    cb.dst[1] = dst[1] - sy + oy;
    cb.dst[2] = dst[2] + 2.0f * sx;
    cb.dst[3] = dst[3] + 2.0f * sy;
    cb.quadPx[0] = sizePx[0] + 2.0f * spread;
    cb.quadPx[1] = sizePx[1] + 2.0f * spread;
    cb.radiusPx = radius;
    cb.mode = 2.0f;
    cb.color[0] = 0.0f;
    cb.color[1] = 0.0f;
    cb.color[2] = 0.0f;
    cb.color[3] = opacity;
    cb.fx[0] = spread;
    cb.mb[0] = 0.0f;
    cb.mb[1] = 1.0f;
    cb.mb[2] = 1.0f;
    cb.mb[3] = 0.0f;
    DrawSolid(pass, cb);
}

void DrawQuadShadow(ComposePass& pass, const float corners[4][2], const float centerPx[2],
                    float radius, const ScreenMask* mask, float spread, const float offsetPx[2],
                    float opacity, float renderW, float renderH) {
    float minX = std::numeric_limits<float>::max();
    float maxX = std::numeric_limits<float>::lowest();
    float minY = std::numeric_limits<float>::max();
    float maxY = std::numeric_limits<float>::lowest();
    for (int i = 0; i < 4; ++i) {
        minX = std::min(minX, corners[i][0]);
        maxX = std::max(maxX, corners[i][0]);
        minY = std::min(minY, corners[i][1]);
        maxY = std::max(maxY, corners[i][1]);
    }
    // The render box must contain the whole penumbra, or it clips clean.
    const float boxW = (maxX - minX) + 2.0f * spread;
    const float boxH = (maxY - minY) + 2.0f * spread;
    const float originX = centerPx[0] + minX - spread + offsetPx[0];
    const float originY = centerPx[1] + minY - spread + offsetPx[1];
    auto local = [&](int i, float out[2]) {
        out[0] = corners[i][0] - minX + spread;
        out[1] = corners[i][1] - minY + spread;
    };
    float tl[2], tr[2], br[2], bl[2];
    local(0, tl);
    local(1, tr);
    local(2, br);
    local(3, bl);
    const float originForMask[2] = {centerPx[0] + minX - spread, centerPx[1] + minY - spread};
    const float renderPx[2] = {renderW, renderH};
    float maskRect[4];
    float maskRadius = 0.0f;
    ShadowMaskFields(mask, originForMask, renderPx, maskRect, &maskRadius);

    LayerCB cb = {};
    cb.dst[0] = originX / renderW;
    cb.dst[1] = originY / renderH;
    cb.dst[2] = boxW / renderW;
    cb.dst[3] = boxH / renderH;
    cb.quadPx[0] = boxW;
    cb.quadPx[1] = boxH;
    cb.radiusPx = radius;
    cb.mode = 12.0f;
    cb.color[0] = cb.color[1] = cb.color[2] = 0.0f;
    cb.color[3] = opacity;
    cb.fx[0] = tl[0];
    cb.fx[1] = tl[1];
    cb.fx[2] = tr[0];
    cb.fx[3] = tr[1];
    cb.srcPrev[0] = br[0];
    cb.srcPrev[1] = br[1];
    cb.srcPrev[2] = bl[0];
    cb.srcPrev[3] = bl[1];
    std::memcpy(cb.dstPrev, maskRect, sizeof(cb.dstPrev));
    cb.mb[0] = 0.0f;
    cb.mb[1] = spread;
    cb.mb[2] = 1.0f;
    cb.mb[3] = maskRadius;
    DrawSolid(pass, cb);
}

void DrawCursorMath(ComposePass& pass, const float center[2], float sizePx, float alpha,
                    const float clip[4], float renderW, float renderH, float outDst[4]) {
    const float w = sizePx / renderW;
    const float h = sizePx / renderH;
    outDst[0] = center[0] - w * 0.5f;
    outDst[1] = center[1] - h * 0.5f;
    outDst[2] = w;
    outDst[3] = h;
    LayerCB cb = {};
    std::memcpy(cb.dst, outDst, sizeof(cb.dst));
    cb.quadPx[0] = sizePx;
    cb.quadPx[1] = sizePx;
    cb.mode = 4.0f;
    cb.color[0] = 1.0f;
    cb.color[1] = 1.0f;
    cb.color[2] = 1.0f;
    cb.color[3] = alpha;
    std::memcpy(cb.fx, clip, sizeof(cb.fx));
    DrawSolid(pass, cb);
}

} // namespace windowrec
