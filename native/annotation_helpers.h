#pragma once

#include <string>

#include "compositor_draw.h"

namespace windowrec {

// Figure arrow geometry in the 100x100 reference viewBox (TL/TR/BR/BL px per
// segment); unknown directions fall back to "right".
void ArrowSegmentsViewbox(const std::string& direction, float segments[3][4]);

// Maps viewBox segments to local quad pixels with uniform xMidYMid meet scaling
// and centred offset; returns half the scaled stroke width.
float ArrowLocalGeometry(const std::string& direction, float strokeWidthViewbox,
                          const float quadPx[2], float segments[3][4]);

// `object-contain` fit of an image (imageW x imageH) inside dst=[x,y,w,h],
// centred; quadPx is dst's pixel size (used only for aspect); writes fit rect.
void ImageFitContain(const float dst[4], float imageW, float imageH, const float quadPx[2],
                     float fit[4]);

// Privacy blur annotation placement (subset of frame_geometry::PrivacyMask).
struct PrivacyMask {
    float dst[4] = {0, 0, 0, 0};
    float quadPx[2] = {0, 0};
    bool hasWarp = false;
    float warp[4][2] = {}; // TL, TR, BR, BL
    bool projective = false;
    float strength = 1.0f;
    bool ovalOk = true;
};

// Mode-10 warp fields: dst_prev (TL,TR), src_prev (BR,BL), mb=[0,0,1,projective]
// when warped; all zeros otherwise.
void PrivacyWarpFields(const PrivacyMask& mask, float dstPrev[4], float srcPrev[4], float mb[4]);

// Arrow figure annotation (mode 9): segments from direction/stroke, color RGBA.
void DrawFigureAnnotation(ComposePass& pass, const std::string& direction, float strokeWidth,
                          const float color[4], const float dst[4], const float quadPx[2]);

// Image annotation (mode 7): binds sprite at t2, contain-fits inside dst.
void DrawImageAnnotation(ComposePass& pass, ID3D11ShaderResourceView* srv, float imageW,
                         float imageH, const float dst[4], const float quadPx[2]);

// Privacy blur/mosaic annotation (mode 10): binds ann_copy at t2, uses mask
// warp fields, and builds the fx vec from style flags.
void DrawBlurAnnotation(ComposePass& pass, ID3D11ShaderResourceView* annCopySrv,
                        const PrivacyMask& mask, bool isBlur, float amount, bool isOval,
                        bool tinted, const float tint[4]);

} // namespace windowrec
