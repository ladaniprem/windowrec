#include "compositor_annotations.h"

#include <cmath>
#include <cstdio>
#include <cstring>

namespace windowrec {
namespace {

void AnnotationDstIn(const float anchor[4], float x, float y, float w, float h, float dst[4]) {
    dst[0] = anchor[0] + x * anchor[2];
    dst[1] = anchor[1] + y * anchor[3];
    dst[2] = w * anchor[2];
    dst[3] = h * anchor[3];
}

} // namespace

int DrawAnnotations(ComposePass& pass, ID3D11Texture2D* dstTextView,
                    ID3D11Texture2D* annCopy, ID3D11ShaderResourceView* annCopySrv,
                    const std::vector<AnnotationItem>& annotations, float t, bool privacy,
                    float renderW, float renderH, ID3D11Device* device, ImageCache* imageCache,
                    const std::function<RgbaPixels(const std::string&)>& loadImage,
                    TextRasterizer* textRasterizer, TextAnnotationCache* textCache) {
    auto visible = [&](const AnnotationItem& a) {
        return t >= a.startSec && t < a.endSec && ((a.kind == "blur") == privacy);
    };
    bool needsCopy = false;
    for (const auto& a : annotations) {
        if (visible(a) && a.kind == "blur" && a.hasBlur) {
            needsCopy = true;
            break;
        }
    }
    if (needsCopy && dstTextView && annCopy && annCopySrv) {
        // CopySubresourceRegion (not CopyResource): only mip 0 is filled, then
        // the GPU derives the rest.
        pass.ctx->CopySubresourceRegion(annCopy, 0, 0, 0, 0, dstTextView, 0, nullptr);
        pass.ctx->GenerateMips(annCopySrv);
    }

    int drawn = 0;
    for (const auto& a : annotations) {
        if (!visible(a)) continue;
        float dst[4];
        AnnotationDstIn(a.anchor, a.x, a.y, a.w, a.h, dst);
        const float quadPx[2] = {dst[2] * renderW, dst[3] * renderH};
        if (quadPx[0] <= 0.0f || quadPx[1] <= 0.0f) continue;

        if (a.kind == "figure") {
            DrawFigureAnnotation(pass, a.direction, a.strokeWidth, a.figureColor, dst, quadPx);
            ++drawn;
        } else if (a.kind == "blur") {
            if (!a.hasBlur || !annCopySrv) continue;
            DrawBlurAnnotation(pass, annCopySrv, a.mask, a.isBlur, a.amount, a.isOval, a.tinted,
                               a.tint);
            ++drawn;
        } else if (a.kind == "image") {
            if (a.imagePath.empty() || !device || !imageCache || !loadImage) continue;
            try {
                CachedImage image = imageCache->GetOrLoad(device, a.imagePath, loadImage);
                if (image.width == 0 || image.height == 0) continue;
                DrawImageAnnotation(pass, image.srv.Get(), static_cast<float>(image.width),
                                    static_cast<float>(image.height), dst, quadPx);
                ++drawn;
            } catch (const std::exception& e) {
                fprintf(stderr, "[annotation image] %s: %s\n", a.id.c_str(), e.what());
            }
        } else if (a.kind == "text") {
            if (!textCache) continue;
            if (DrawTextAnnotation(pass, textRasterizer, device, *textCache, a.id, a.text, dst,
                                   quadPx, renderW, renderH, a.animation,
                                   (t - a.startSec) * 1000.0f, (a.endSec - a.startSec) * 1000.0f)) {
                ++drawn;
            }
        }
    }
    ID3D11ShaderResourceView* none[1] = {nullptr};
    pass.ctx->PSSetShaderResources(2, 1, none);
    return drawn;
}

} // namespace windowrec
