#pragma once

#include <cstdint>
#include <functional>
#include <string>
#include <vector>

#include "annotation_helpers.h"
#include "annotation_text.h"
#include "compositor_draw.h"
#include "compositor_images.h"
#include "text_windows.h"

namespace windowrec {

struct AnnotationItem {
    std::string id;
    std::string kind; // "figure" | "blur" | "image" | "text"
    float x = 0, y = 0, w = 0, h = 0;              // box inside anchor
    float anchor[4] = {0, 0, 1, 1};                // anchor rect in output space
    float startSec = 0, endSec = 0;

    // figure
    std::string direction = "right";
    float strokeWidth = 4.0f;
    float figureColor[4] = {1, 1, 1, 1};

    // blur
    bool hasBlur = false;
    PrivacyMask mask;
    bool isBlur = true;
    float amount = 1.0f;
    bool isOval = false;
    bool tinted = true;
    float tint[4] = {0, 0, 0, 1};

    // image
    std::string imagePath;

    // text
    TextSpec text;
    std::string animation;
};

// draw_annotations: filters to [startSec, endSec) and privacy kind; copies the
// composed RT into ann_copy and generates mips once when any visible blur needs
// it; computes dst from anchor + x/y/w/h; dispatches figure/blur/image/text and
// unbinds t2. Returns number of layers drawn (text/image failures are logged and
// skipped). Pass `privacy == true` to draw blur annotations, false for the rest.
int DrawAnnotations(ComposePass& pass, ID3D11Texture2D* dstTextView,
                    ID3D11Texture2D* annCopy, ID3D11ShaderResourceView* annCopySrv,
                    const std::vector<AnnotationItem>& annotations, float t, bool privacy,
                    float renderW, float renderH, ID3D11Device* device, ImageCache* imageCache,
                    const std::function<RgbaPixels(const std::string&)>& loadImage,
                    TextRasterizer* textRasterizer, TextAnnotationCache* textCache);

} // namespace windowrec
