#include "annotation_helpers.h"

#include <algorithm>
#include <cmath>
#include <cstring>
#include <string>

namespace windowrec {
namespace {

void Copy4(float dst[4], const float src[4]) { std::memcpy(dst, src, 4 * sizeof(float)); }

} // namespace

void ArrowSegmentsViewbox(const std::string& direction, float segments[3][4]) {
    auto set = [&](float a[4], float b[4], float c[4]) {
        Copy4(segments[0], a);
        Copy4(segments[1], b);
        Copy4(segments[2], c);
    };
    if (direction == "up") {
        const float a[4] = {50, 20, 50, 80}, b[4] = {50, 20, 35, 35}, c[4] = {50, 20, 65, 35};
        set(const_cast<float*>(a), const_cast<float*>(b), const_cast<float*>(c));
    } else if (direction == "down") {
        const float a[4] = {50, 20, 50, 80}, b[4] = {50, 80, 35, 65}, c[4] = {50, 80, 65, 65};
        set(const_cast<float*>(a), const_cast<float*>(b), const_cast<float*>(c));
    } else if (direction == "left") {
        const float a[4] = {80, 50, 20, 50}, b[4] = {20, 50, 35, 35}, c[4] = {20, 50, 35, 65};
        set(const_cast<float*>(a), const_cast<float*>(b), const_cast<float*>(c));
    } else if (direction == "up-right") {
        const float a[4] = {25, 75, 75, 25}, b[4] = {75, 25, 53.8f, 25}, c[4] = {75, 25, 75, 46.2f};
        set(const_cast<float*>(a), const_cast<float*>(b), const_cast<float*>(c));
    } else if (direction == "up-left") {
        const float a[4] = {75, 75, 25, 25}, b[4] = {25, 25, 25, 46.2f}, c[4] = {25, 25, 46.2f, 25};
        set(const_cast<float*>(a), const_cast<float*>(b), const_cast<float*>(c));
    } else if (direction == "down-right") {
        const float a[4] = {25, 25, 75, 75}, b[4] = {75, 75, 75, 53.8f}, c[4] = {75, 75, 53.8f, 75};
        set(const_cast<float*>(a), const_cast<float*>(b), const_cast<float*>(c));
    } else if (direction == "down-left") {
        const float a[4] = {75, 25, 25, 75}, b[4] = {25, 75, 46.2f, 75}, c[4] = {25, 75, 25, 53.8f};
        set(const_cast<float*>(a), const_cast<float*>(b), const_cast<float*>(c));
    } else {
        // "right" and anything unrecognized: same default as the app schema.
        const float a[4] = {20, 50, 80, 50}, b[4] = {80, 50, 65, 35}, c[4] = {80, 50, 65, 65};
        set(const_cast<float*>(a), const_cast<float*>(b), const_cast<float*>(c));
    }
}

float ArrowLocalGeometry(const std::string& direction, float strokeWidthViewbox,
                         const float quadPx[2], float segments[3][4]) {
    const float scale = std::min(quadPx[0], quadPx[1]) / 100.0f;
    const float off[2] = {(quadPx[0] - 100.0f * scale) * 0.5f,
                          (quadPx[1] - 100.0f * scale) * 0.5f};
    float viewBox[3][4];
    ArrowSegmentsViewbox(direction, viewBox);
    for (int i = 0; i < 3; ++i) {
        segments[i][0] = off[0] + viewBox[i][0] * scale;
        segments[i][1] = off[1] + viewBox[i][1] * scale;
        segments[i][2] = off[0] + viewBox[i][2] * scale;
        segments[i][3] = off[1] + viewBox[i][3] * scale;
    }
    return (std::max(strokeWidthViewbox, 0.0f) * scale) * 0.5f;
}

void ImageFitContain(const float dst[4], float imageW, float imageH, const float quadPx[2],
                     float fit[4]) {
    const float boxAspect = quadPx[0] / quadPx[1];
    const float imgAspect = imageW / imageH;
    float fitW, fitH;
    if (imgAspect > boxAspect) {
        fitW = dst[2];
        fitH = dst[3] * (boxAspect / imgAspect);
    } else {
        fitW = dst[2] * (imgAspect / boxAspect);
        fitH = dst[3];
    }
    fit[0] = dst[0] + (dst[2] - fitW) * 0.5f;
    fit[1] = dst[1] + (dst[3] - fitH) * 0.5f;
    fit[2] = fitW;
    fit[3] = fitH;
}

void PrivacyWarpFields(const PrivacyMask& mask, float dstPrev[4], float srcPrev[4], float mb[4]) {
    if (!mask.hasWarp) {
        for (int i = 0; i < 4; ++i) dstPrev[i] = srcPrev[i] = mb[i] = 0.0f;
        return;
    }
    dstPrev[0] = mask.warp[0][0];
    dstPrev[1] = mask.warp[0][1];
    dstPrev[2] = mask.warp[1][0];
    dstPrev[3] = mask.warp[1][1];
    srcPrev[0] = mask.warp[2][0];
    srcPrev[1] = mask.warp[2][1];
    srcPrev[2] = mask.warp[3][0];
    srcPrev[3] = mask.warp[3][1];
    mb[0] = 0.0f;
    mb[1] = 0.0f;
    mb[2] = 1.0f;
    mb[3] = mask.projective ? 1.0f : 0.0f;
}

void DrawFigureAnnotation(ComposePass& pass, const std::string& direction, float strokeWidth,
                          const float color[4], const float dst[4], const float quadPx[2]) {
    float segments[3][4];
    const float halfStroke = ArrowLocalGeometry(direction, strokeWidth, quadPx, segments);
    LayerCB cb = {};
    Copy4(cb.dst, dst);
    cb.quadPx[0] = quadPx[0];
    cb.quadPx[1] = quadPx[1];
    cb.mode = 9.0f;
    Copy4(cb.color, color);
    Copy4(cb.fx, segments[0]);
    Copy4(cb.srcPrev, segments[1]);
    Copy4(cb.dstPrev, segments[2]);
    cb.mb[0] = 1.0f;
    cb.mb[1] = halfStroke;
    DrawSolid(pass, cb);
}

void DrawImageAnnotation(ComposePass& pass, ID3D11ShaderResourceView* srv, float imageW,
                         float imageH, const float dst[4], const float quadPx[2]) {
    float fit[4];
    ImageFitContain(dst, imageW, imageH, quadPx, fit);
    ID3D11ShaderResourceView* srvs[1] = {srv};
    pass.ctx->PSSetShaderResources(2, 1, srvs);
    LayerCB cb = {};
    Copy4(cb.dst, fit);
    cb.src[0] = 0.0f;
    cb.src[1] = 0.0f;
    cb.src[2] = 1.0f;
    cb.src[3] = 1.0f;
    cb.quadPx[0] = fit[2] * quadPx[0] / dst[2];
    cb.quadPx[1] = fit[3] * quadPx[1] / dst[3];
    cb.mode = 7.0f;
    cb.color[0] = cb.color[1] = cb.color[2] = cb.color[3] = 1.0f;
    cb.fx[0] = 0.0f;
    cb.fx[1] = 0.0f;
    cb.fx[2] = 1.0f;
    cb.fx[3] = 1.0f;
    DrawSolid(pass, cb);
}

void DrawBlurAnnotation(ComposePass& pass, ID3D11ShaderResourceView* annCopySrv,
                        const PrivacyMask& mask, bool isBlur, float amount, bool isOval,
                        bool tinted, const float tint[4]) {
    ID3D11ShaderResourceView* srvs[1] = {annCopySrv};
    pass.ctx->PSSetShaderResources(2, 1, srvs);
    float dstPrev[4], srcPrev[4], mb[4];
    PrivacyWarpFields(mask, dstPrev, srcPrev, mb);
    LayerCB cb = {};
    Copy4(cb.dst, mask.dst);
    cb.quadPx[0] = mask.quadPx[0];
    cb.quadPx[1] = mask.quadPx[1];
    cb.mode = 10.0f;
    Copy4(cb.color, tint);
    cb.fx[0] = isBlur ? 1.0f : 0.0f;
    cb.fx[1] = std::max(amount, 1.0f) * mask.strength;
    cb.fx[2] = isOval ? 1.0f : 0.0f;
    cb.fx[3] = tinted ? 1.0f : 0.0f;
    Copy4(cb.srcPrev, srcPrev);
    Copy4(cb.dstPrev, dstPrev);
    Copy4(cb.mb, mb);
    DrawSolid(pass, cb);
}

} // namespace windowrec
