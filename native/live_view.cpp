#include "live_view.h"

#include <algorithm>
#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstring>
#include <memory>
#include <stdexcept>
#include <thread>
#include <vector>

#ifdef WINDOWREC_BRIDGE_FFMPEG
#include <d3d11.h>

#include "annotation_text.h"
#include "compositor_background.h"
#include "compositor_cursor.h"
#include "compositor_draw.h"
#include "compositor_images.h"
#include "compositor_layers.h"
#include "compositor_state.h"
#include "compositor_surface.h"
#include "compositor_targets.h"
#include "cursor_sample.h"
#include "cursor_sprite.h"
#include "decoder.h"
#include "image_decode.h"
#include "shared_ring.h"
#include "d3d_windows.h"
#include "shaders.h"
#include "text_windows.h"
#endif

namespace windowrec {

#ifdef WINDOWREC_BRIDGE_FFMPEG
namespace {
using namespace std::chrono_literals;

struct FrameSize {
    uint32_t w = 0;
    uint32_t h = 0;
    bool operator!=(const FrameSize& other) const { return w != other.w || h != other.h; }
};

} // namespace

Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> MakeArrowCursorSpriteSrv(
    ID3D11Device* device, uint32_t* width, uint32_t* height, float hotspot[2]) {
    const std::vector<uint8_t> pixels = MakeArrowCursorSprite(width, height, hotspot);
    if (!width || !height) return nullptr;
    return RgbaSrv(device, pixels.data(), *width, *height);
}

namespace {

struct FigureSegment {
    float x0, y0, x1, y1;
};

void FigureSegments(const std::string& direction, FigureSegment out[3]) {
    if (direction == "up") {
        out[0] = {50, 20, 50, 80}; out[1] = {50, 20, 35, 35}; out[2] = {50, 20, 65, 35};
    } else if (direction == "down") {
        out[0] = {50, 20, 50, 80}; out[1] = {50, 80, 35, 65}; out[2] = {50, 80, 65, 65};
    } else if (direction == "left") {
        out[0] = {80, 50, 20, 50}; out[1] = {20, 50, 35, 35}; out[2] = {20, 50, 35, 65};
    } else if (direction == "up-right") {
        out[0] = {25, 75, 75, 25}; out[1] = {75, 25, 53.8f, 25}; out[2] = {75, 25, 75, 46.2f};
    } else if (direction == "up-left") {
        out[0] = {75, 75, 25, 25}; out[1] = {25, 25, 25, 46.2f}; out[2] = {25, 25, 46.2f, 25};
    } else if (direction == "down-right") {
        out[0] = {25, 25, 75, 75}; out[1] = {75, 75, 75, 53.8f}; out[2] = {75, 75, 53.8f, 75};
    } else if (direction == "down-left") {
        out[0] = {75, 25, 25, 75}; out[1] = {25, 75, 46.2f, 75}; out[2] = {25, 75, 25, 53.8f};
    } else {
        out[0] = {20, 50, 80, 50}; out[1] = {80, 50, 65, 35}; out[2] = {80, 50, 65, 65};
    }
}

struct TiltCorner {
    float x = 0.0f;
    float y = 0.0f;
};

float Deg2Rad(float d) { return d * 3.14159265358979323846f / 180.0f; }

TiltCorner RotateTiltPoint(float x, float y, const float rot[3]) {
    const float a = Deg2Rad(rot[0]), b = Deg2Rad(rot[1]), g = Deg2Rad(rot[2]);
    const float ca = std::cos(a), sa = std::sin(a);
    const float cb = std::cos(b), sb = std::sin(b);
    const float cg = std::cos(g), sg = std::sin(g);
    float px = x, py = y, pz = 0.0f;
    px = px * cg - py * sg;
    py = x * sg + y * cg;
    const float px2 = px * cb + pz * sb;
    pz = -px * sb + pz * cb;
    const float py2 = py * ca - pz * sa;
    pz = py * sa + pz * ca;
    return {px2, py2};
}

bool ProjectTiltScaled(float width, float height, float scale, const float rot[3],
                       float perspective, TiltCorner out[4]) {
    const float hw = width * 0.5f * scale;
    const float hh = height * 0.5f * scale;
    const float xs[4] = {-hw, hw, hw, -hw};
    const float ys[4] = {-hh, -hh, hh, hh};
    for (int i = 0; i < 4; ++i) {
        const float a = Deg2Rad(rot[0]), b = Deg2Rad(rot[1]), g = Deg2Rad(rot[2]);
        const float ca = std::cos(a), sa = std::sin(a);
        const float cb = std::cos(b), sb = std::sin(b);
        const float cg = std::cos(g), sg = std::sin(g);
        const float x = xs[i], y = ys[i];
        float px = x * cg - y * sg;
        float py = x * sg + y * cg;
        float pz = 0.0f;
        const float px2 = px * cb + pz * sb;
        pz = -px * sb + pz * cb;
        const float py2 = py * ca - pz * sa;
        pz = py * sa + pz * ca;
        if (perspective > 0.0f) {
            const float denom = perspective - pz;
            if (denom <= 0.0f) return false;
            const float f = perspective / denom;
            out[i] = {px2 * f, py2 * f};
        } else {
            out[i] = {px2, py2};
        }
    }
    return true;
}

bool TiltedScreenCorners(float width, float height, const float rot[3], TiltCorner corners[4]) {
    const float perspective = std::min(width, height) * 1.6f;
    const float halfW = width * 0.5f, halfH = height * 0.5f;
    float scale = 1.0f;
    if (!ProjectTiltScaled(width, height, scale, rot, perspective, corners)) return false;
    for (int iter = 0; iter < 8; ++iter) {
        float maxX = 0.0f, maxY = 0.0f;
        for (int ci = 0; ci < 4; ++ci) {
            const TiltCorner& c = corners[ci];
            maxX = std::max(maxX, std::fabs(c.x));
            maxY = std::max(maxY, std::fabs(c.y));
        }
        if (maxX <= 0.0f || maxY <= 0.0f) break;
        const float fit = std::min(halfW / maxX, halfH / maxY);
        if (fit >= 0.999f) break;
        scale *= fit;
        TiltCorner next[4];
        if (!ProjectTiltScaled(width, height, scale, rot, perspective, next)) break;
        std::copy(next, next + 4, corners);
    }
    return true;
}

std::vector<uint8_t> RasterizeFigureArrow(const AnnotationConfig& ann, uint32_t width,
                                          uint32_t height) {
    float color[4] = {1, 1, 1, 1};
    ParseHex(ann.figureColor, color);
    FigureSegment segments[3];
    FigureSegments(ann.figureDirection, segments);
    const float scale = std::min(static_cast<float>(width), static_cast<float>(height)) / 100.0f;
    const float offX = (static_cast<float>(width) - 100.0f * scale) * 0.5f;
    const float offY = (static_cast<float>(height) - 100.0f * scale) * 0.5f;
    for (FigureSegment& s : segments) {
        s.x0 = offX + s.x0 * scale;
        s.y0 = offY + s.y0 * scale;
        s.x1 = offX + s.x1 * scale;
        s.y1 = offY + s.y1 * scale;
    }
    const float halfStroke =
        std::max(0.6f, std::max(0.0f, ann.figureStrokeWidth) * scale * 0.5f);
    std::vector<uint8_t> pixels(static_cast<size_t>(width) * height * 4, 0);
    for (uint32_t y = 0; y < height; ++y) {
        for (uint32_t x = 0; x < width; ++x) {
            const float px = static_cast<float>(x) + 0.5f;
            const float py = static_cast<float>(y) + 0.5f;
            float best = 1e9f;
            for (const FigureSegment& s : segments) {
                const float dx = s.x1 - s.x0;
                const float dy = s.y1 - s.y0;
                const float len2 = std::max(dx * dx + dy * dy, 1e-6f);
                const float t = std::clamp(((px - s.x0) * dx + (py - s.y0) * dy) / len2, 0.0f, 1.0f);
                const float cx = s.x0 + dx * t;
                const float cy = s.y0 + dy * t;
                const float dist = std::hypot(px - cx, py - cy);
                best = std::min(best, dist);
            }
            const float cover = std::clamp((halfStroke + 0.75f - best) / 1.5f, 0.0f, 1.0f);
            if (cover <= 0.0f) continue;
            const size_t at = (static_cast<size_t>(y) * width + x) * 4;
            pixels[at] = static_cast<uint8_t>(std::clamp(color[0], 0.0f, 1.0f) * 255.0f);
            pixels[at + 1] = static_cast<uint8_t>(std::clamp(color[1], 0.0f, 1.0f) * 255.0f);
            pixels[at + 2] = static_cast<uint8_t>(std::clamp(color[2], 0.0f, 1.0f) * 255.0f);
            pixels[at + 3] = static_cast<uint8_t>(
                std::clamp(cover * std::clamp(color[3], 0.0f, 1.0f), 0.0f, 1.0f) * 255.0f);
        }
    }
    return pixels;
}

} // namespace

bool RenderComposedRgba(Gpu& gpu, CompositorShaders& shaders, CoreStates& states,
                        Decoder& screen, Decoder* webcam, uint32_t width, uint32_t height,
                        Targets& targets, Nv12SrvCache& cache, ImageCache* imageCache,
                        WebcamEffectState* webcamFx, TextRasterizer* textRasterizer,
                        TextAnnotationCache* textCache, const PreviewLayout& layout,
                        const CursorDrawState& cursor, const CursorSpriteResource& cursorSprite,
                        std::vector<uint8_t>& out) {
    const FrameSize size{width, height};
    AVFrame* sframe = screen.CurFrame();
    if (!sframe) return false;

    ComposePass pass;
    pass.device = gpu.device.Get();
    pass.ctx = gpu.context.Get();
    pass.mainRtv = targets.rtv.Get();
    pass.renderW = size.w;
    pass.renderH = size.h;
    pass.layerCb = states.cbuf.Get();
    pass.rangeCb[0] = states.rangeCb[0].Get();
    pass.rangeCb[1] = states.rangeCb[1].Get();
    pass.vsMain = shaders.vsMain.Get();
    pass.psMain = shaders.psMain.Get();
    pass.psModels = shaders.psMainModels.Get();
    pass.psY = shaders.psY.Get();
    pass.psUv = shaders.psUv.Get();
    pass.sampler = states.sampler.Get();
    pass.blend = states.blend.Get();
    pass.blendNone = states.blendNone.Get();
    pass.blendAdd = states.blendAdd.Get();
    pass.srvCache = &cache;

    const float* clear = layout.bg;
    BeginCompose(gpu.context.Get(), targets.rtv.Get(), static_cast<float>(size.w),
                 static_cast<float>(size.h), pass.vsMain, pass.psMain, pass.sampler,
                 pass.blend, clear);

    if (layout.backgroundKind == "gradient" || layout.backgroundKind == "image") {
        Background bg;
        if (layout.backgroundKind == "gradient") {
            bg.kind = BackgroundKind::Gradient;
            bg.stops = layout.backgroundStops;
            bg.offsets = layout.backgroundOffsets;
            bg.angleDeg = layout.backgroundAngleDeg;
        } else {
            bg.kind = BackgroundKind::Image;
            bg.imagePath = layout.backgroundPath;
        }
        const float fullDst[4] = {0.0f, 0.0f, 1.0f, 1.0f};
        const float fullQuad[2] = {static_cast<float>(size.w), static_cast<float>(size.h)};
        DrawWebcamBackground(pass, &bg, fullDst, fullQuad, 0.0f, gpu.device.Get(), imageCache,
                             LoadImagePixels);
    }

    LayerCB screenCb = {};
    std::copy(layout.screenDst, layout.screenDst + 4, screenCb.dst);
    std::copy(layout.zoomSrc, layout.zoomSrc + 4, screenCb.src);
    if ((layout.frameKind == "window" || layout.frameKind == "window-light" ||
         layout.frameKind == "window-dark" || layout.frameKind == "laptop" ||
         layout.frameKind == "phone" || layout.frameKind == "monitor") &&
        layout.screenDst[2] > 1e-4f && layout.screenDst[3] > 1e-4f) {
        const bool device = layout.frameKind == "laptop" || layout.frameKind == "phone" ||
                            layout.frameKind == "monitor";
        const float minSide =
            std::min(static_cast<float>(size.w), static_cast<float>(size.h));
        if (device) {
            const float sW = layout.screenDst[2] * static_cast<float>(size.w);
            const float sH = layout.screenDst[3] * static_cast<float>(size.h);
            const float unit =
                std::max(sW / static_cast<float>(size.w), sH / static_cast<float>(size.h)) * minSide;
            if (unit > 1.0f) {
                const float rim = 0.0053f;
                float sideBezel = 0.0178f, bottomBezel = 0.0178f;
                float thickness = 0.0284f;
                float shellTop = 0.0109f, shellBottom = 0.0109f;
                float kindId = 3.0f;
                if (layout.frameKind == "laptop") {
                    sideBezel = 0.0356f;
                    bottomBezel = 0.0409f;
                    thickness = 0.0284f;
                    shellTop = 0.046f;
                    shellBottom = 0.0074f;
                    kindId = 1.0f;
                } else if (layout.frameKind == "phone") {
                    sideBezel = 0.014f;
                    bottomBezel = 0.014f;
                    thickness = 0.05f;
                    kindId = 2.0f;
                }
                const float m0 = sideBezel + rim, m1 = sideBezel + rim;
                const float m2 = sideBezel + rim, m3 = bottomBezel + rim;
                const float overlap = 1.25f / unit;
                if (layout.frameKind == "phone") {
                    const float inner = std::max(layout.screenRadiusPx / unit - overlap, 0.0f);
                    shellTop = inner + 0.5f * (m0 + overlap + m1 + overlap);
                    shellBottom = inner + 0.5f * (m0 + overlap + m3 + overlap);
                }
                const float centerX =
                    (layout.screenDst[0] + layout.screenDst[2] * 0.5f) * static_cast<float>(size.w);
                const float centerY =
                    (layout.screenDst[1] + layout.screenDst[3] * 0.5f) * static_cast<float>(size.h);
                const float bodyW = sW + (m0 + m2) * unit;
                const float bodyH = sH + (m1 + m3) * unit;
                const float pad = 0.8f * unit;
                const float bottomPad =
                    layout.frameKind == "laptop" ? 2.2f * unit
                    : layout.frameKind == "monitor" ? 1.2f * unit
                                                     : 0.25f * unit;
                const float x0 = centerX - bodyW * 0.5f - pad;
                const float y0 = centerY - bodyH * 0.5f - pad;
                const float x1 = centerX + bodyW * 0.5f + pad;
                const float y1 = centerY + bodyH * 0.5f + bottomPad;
                const float bw = std::max(1.0f, x1 - x0);
                const float bh = std::max(1.0f, y1 - y0);
                LayerCB deviceCb = {};
                deviceCb.dst[0] = x0 / static_cast<float>(size.w);
                deviceCb.dst[1] = y0 / static_cast<float>(size.h);
                deviceCb.dst[2] = bw / static_cast<float>(size.w);
                deviceCb.dst[3] = bh / static_cast<float>(size.h);
                deviceCb.src[0] = x0 - centerX;
                deviceCb.src[1] = y0 - centerY;
                deviceCb.src[2] = std::min(sW, sH) * 1.6f;
                deviceCb.src[3] = unit;
                deviceCb.quadPx[0] = bw;
                deviceCb.quadPx[1] = bh;
                deviceCb.radiusPx = shellTop;
                deviceCb.mode = 17.0f;
                const bool dark = layout.frameTheme != "light" &&
                                  layout.frameKind != "window-light";
                deviceCb.color[0] = kindId;
                deviceCb.color[1] = dark ? 1.0f : 0.0f;
                deviceCb.color[2] = shellBottom;
                deviceCb.color[3] = 1.0f;
                deviceCb.fx[3] = thickness;
                deviceCb.srcPrev[0] = m0;
                deviceCb.srcPrev[1] = m1;
                deviceCb.srcPrev[2] = m2;
                deviceCb.srcPrev[3] = m3;
                deviceCb.mb[0] = sW * 0.5f / unit;
                deviceCb.mb[1] = sH * 0.5f / unit;
                deviceCb.dstPrev[0] = layout.frameKind == "laptop" ? 2.05f : 0.0f;
                deviceCb.dstPrev[1] = layout.screenRadiusPx / unit;
                deviceCb.dstPrev[2] = overlap;
                DrawSolid(pass, deviceCb);
            }
        } else {
            const float inset = std::max(2.0f, minSide * 0.018f);
            LayerCB frameCb = {};
            frameCb.dst[0] = layout.screenDst[0] - inset / static_cast<float>(size.w);
            frameCb.dst[1] = layout.screenDst[1] - inset / static_cast<float>(size.h);
            frameCb.dst[2] = layout.screenDst[2] + 2.0f * inset / static_cast<float>(size.w);
            frameCb.dst[3] = layout.screenDst[3] + 2.0f * inset / static_cast<float>(size.h);
            frameCb.quadPx[0] = frameCb.dst[2] * static_cast<float>(size.w);
            frameCb.quadPx[1] = frameCb.dst[3] * static_cast<float>(size.h);
            frameCb.radiusPx = layout.screenRadiusPx + inset;
            frameCb.mode = 1.0f;
            const bool light = layout.frameTheme == "light" || layout.frameKind == "window-light";
            frameCb.color[0] = light ? 0.84f : 0.12f;
            frameCb.color[1] = light ? 0.85f : 0.13f;
            frameCb.color[2] = light ? 0.87f : 0.16f;
            frameCb.color[3] = 1.0f;
            DrawSolid(pass, frameCb);
        }
    }
    screenCb.quadPx[0] = layout.screenDst[2] * static_cast<float>(size.w);
    screenCb.quadPx[1] = layout.screenDst[3] * static_cast<float>(size.h);
    screenCb.radiusPx = layout.screenRadiusPx;
    screenCb.mode = 0.0f;
    screenCb.color[3] = 1.0f;
    const Nv12SrvPair screenSrvs = cache.Nv12Srvs(sframe);
    if (layout.screenDst[2] > 1e-4f && layout.screenDst[3] > 1e-4f) {
        bool drewTilted = false;
        if (layout.screenTilt) {
            const float planeW = layout.screenDst[2] * static_cast<float>(size.w);
            const float planeH = layout.screenDst[3] * static_cast<float>(size.h);
            TiltCorner corners[4];
            if (TiltedScreenCorners(planeW, planeH, layout.tiltRot, corners)) {
                float maxX = 0.0f, maxY = 0.0f;
                for (const TiltCorner& c : corners) {
                    maxX = std::max(maxX, std::fabs(c.x));
                    maxY = std::max(maxY, std::fabs(c.y));
                }
                const float bboxW = maxX * 2.0f, bboxH = maxY * 2.0f;
                const float cx = (layout.screenDst[0] + layout.screenDst[2] * 0.5f) *
                                 static_cast<float>(size.w);
                const float cy = (layout.screenDst[1] + layout.screenDst[3] * 0.5f) *
                                 static_cast<float>(size.h);
                LayerCB tiltCb = {};
                tiltCb.dst[0] = (cx - bboxW * 0.5f) / static_cast<float>(size.w);
                tiltCb.dst[1] = (cy - bboxH * 0.5f) / static_cast<float>(size.h);
                tiltCb.dst[2] = bboxW / static_cast<float>(size.w);
                tiltCb.dst[3] = bboxH / static_cast<float>(size.h);
                std::copy(layout.zoomSrc, layout.zoomSrc + 4, tiltCb.src);
                tiltCb.quadPx[0] = bboxW;
                tiltCb.quadPx[1] = bboxH;
                tiltCb.radiusPx = layout.screenRadiusPx;
                tiltCb.mode = 8.0f;
                tiltCb.color[3] = 1.0f;
                tiltCb.fx[0] = corners[0].x + bboxW * 0.5f;
                tiltCb.fx[1] = corners[0].y + bboxH * 0.5f;
                tiltCb.fx[2] = corners[1].x + bboxW * 0.5f;
                tiltCb.fx[3] = corners[1].y + bboxH * 0.5f;
                tiltCb.srcPrev[0] = corners[2].x + bboxW * 0.5f;
                tiltCb.srcPrev[1] = corners[2].y + bboxH * 0.5f;
                tiltCb.srcPrev[2] = corners[3].x + bboxW * 0.5f;
                tiltCb.srcPrev[3] = corners[3].y + bboxH * 0.5f;
                tiltCb.dstPrev[0] = planeW;
                tiltCb.dstPrev[1] = planeH;
                DrawVideo(pass, tiltCb, screenSrvs.y.Get(), screenSrvs.uv.Get());
                drewTilted = true;
            }
        }
        if (!drewTilted) {
            DrawVideo(pass, screenCb, screenSrvs.y.Get(), screenSrvs.uv.Get());
        }
    }

    if (webcam && layout.drawWebcam) {
        AVFrame* wframe = webcam->CurFrame();
        if (wframe) {
            LayerCB webcamCb = {};
            std::copy(layout.webcamDst, layout.webcamDst + 4, webcamCb.dst);
            if (layout.webcamMirror) {
                webcamCb.src[0] = 1.0f;
                webcamCb.src[1] = 0.0f;
                webcamCb.src[2] = 0.0f;
                webcamCb.src[3] = 1.0f;
            } else {
                webcamCb.src[0] = 0.0f;
                webcamCb.src[1] = 0.0f;
                webcamCb.src[2] = 1.0f;
                webcamCb.src[3] = 1.0f;
            }
            webcamCb.quadPx[0] = layout.webcamDst[2] * static_cast<float>(size.w);
            webcamCb.quadPx[1] = layout.webcamDst[3] * static_cast<float>(size.h);
            webcamCb.radiusPx = layout.webcamRadiusPx;
            webcamCb.mode = 0.0f;
            webcamCb.color[3] = 1.0f;
            const Nv12SrvPair webcamSrvs = cache.Nv12Srvs(wframe);
            bool effectActive = false;
            if (webcamFx && (layout.webcamEffectMode == "transparent" ||
                             layout.webcamEffectMode == "blur" ||
                             layout.webcamEffectMode == "custom")) {
                if (!webcamFx->attempted) {
                    webcamFx->attempted = true;
                    if (!layout.webcamEffectModelPath.empty() &&
                        Segmenter::RuntimeAvailable()) {
                        try {
                            webcamFx->segmenter =
                                Segmenter::Load(layout.webcamEffectModelPath);
                        } catch (...) {
                            webcamFx->failed = true;
                        }
                    } else {
                        webcamFx->failed = true;
                    }
                }
                if (webcamFx->segmenter && !webcamFx->failed) {
                    try {
                        std::vector<uint8_t> rgb;
                        const float fullSrc[4] = {0.0f, 0.0f, 1.0f, 1.0f};
                        CaptureWebcamRgb(pass, webcamFx->capture, webcamSrvs.y.Get(),
                                         webcamSrvs.uv.Get(), fullSrc, kSegmentationModelWidth,
                                         kSegmentationModelHeight, rgb);
                        BindComposeState(pass.ctx, pass.mainRtv, pass.renderW, pass.renderH,
                                         pass.vsMain, pass.psMain, pass.sampler, pass.blend);
                        const auto& mask = webcamFx->segmenter->Run(rgb);
                        SetWebcamMask(gpu.device.Get(), gpu.context.Get(), webcamFx->mask,
                                      mask.data(), mask.size(), kSegmentationModelWidth,
                                      kSegmentationModelHeight);
                        effectActive = webcamFx->mask.valid();
                    } catch (...) {
                        effectActive = false;
                    }
                }
            }
            if (effectActive && layout.webcamEffectMode == "custom") {
                Background bg;
                if (layout.webcamBgKind == "gradient") {
                    bg.kind = BackgroundKind::Gradient;
                    bg.stops = layout.webcamBgStops;
                    bg.offsets = layout.webcamBgOffsets;
                    bg.angleDeg = layout.webcamBgAngle;
                } else if (layout.webcamBgKind == "image") {
                    bg.kind = BackgroundKind::Image;
                    bg.imagePath = layout.webcamBgPath;
                } else {
                    bg.kind = BackgroundKind::Color;
                    bg.color = layout.webcamBgColor;
                }
                DrawWebcamBackground(pass, &bg, layout.webcamDst, webcamCb.quadPx,
                                     layout.webcamRadiusPx, gpu.device.Get(), imageCache,
                                     LoadImagePixels);
            }
            if (effectActive) {
                webcamCb.fx[0] = 1.0f;
                webcamCb.fx[1] = 1.0f;
                webcamCb.fx[2] = layout.webcamEffectMode == "blur" ? 2.0f : 1.0f;
                webcamCb.fx[3] = layout.webcamEffectBlur;
                ID3D11ShaderResourceView* masks[1] = {webcamFx->mask.srv.Get()};
                pass.ctx->PSSetShaderResources(3, 1, masks);
            }
            DrawVideo(pass, webcamCb, webcamSrvs.y.Get(), webcamSrvs.uv.Get());
            if (effectActive) {
                ID3D11ShaderResourceView* none[1] = {nullptr};
                pass.ctx->PSSetShaderResources(3, 1, none);
            }
        }
    }

    if (!layout.annotations.empty()) {
        const double sourceTime = screen.CurTimeSec();
        const float aspect = static_cast<float>(size.w) / static_cast<float>(size.h);
        bool needsBlurCopy = false;
        for (const AnnotationConfig& ann : layout.annotations) {
            if (ann.kind == "blur") {
                needsBlurCopy = true;
                break;
            }
        }
        if (needsBlurCopy && targets.annCopy && targets.annCopySrv) {
            gpu.context->CopySubresourceRegion(targets.annCopy.Get(), 0, 0, 0, 0,
                                               targets.rt.Get(), 0, nullptr);
            gpu.context->GenerateMips(targets.annCopySrv.Get());
        }
        for (const AnnotationConfig& ann : layout.annotations) {
            const float frameBase[4] = {0.0f, 0.0f, 1.0f, 1.0f};
            const float* base = ann.frameSpace ? frameBase : layout.screenDst;
            const float dst[4] = {base[0] + ann.x * base[2], base[1] + ann.y * base[3],
                                  ann.w * base[2], ann.h * base[3]};
            const float quadPx[2] = {dst[2] * static_cast<float>(size.w),
                                     dst[3] * static_cast<float>(size.h)};
            if (ann.kind == "text" && textRasterizer && textCache) {
                TextSpec spec;
                spec.content = ann.content;
                if (!ann.color.empty()) ParseHex(ann.color, spec.color);
                if (!ann.backgroundColor.empty()) ParseHex(ann.backgroundColor, spec.background);
                const float boxH = base[3] * static_cast<float>(size.h);
                spec.fontSizePx = ann.fontSizeRel * boxH;
                if (!ann.fontFamily.empty()) spec.fontFamily = ann.fontFamily;
                spec.bold = ann.fontWeight == "bold";
                spec.italic = ann.fontStyle == "italic";
                spec.underline = ann.textDecoration == "underline";
                spec.align = ann.textAlign;
                spec.valign = ann.verticalAlign;
                spec.boxPx[0] = static_cast<uint32_t>(std::max(1.0f, quadPx[0]));
                spec.boxPx[1] = static_cast<uint32_t>(std::max(1.0f, quadPx[1]));
                DrawTextAnnotation(pass, textRasterizer, gpu.device.Get(), *textCache, ann.id,
                                   spec, dst, quadPx, static_cast<float>(size.w),
                                   static_cast<float>(size.h), ann.animation,
                                   static_cast<float>((sourceTime - ann.startSec) * 1000.0),
                                   static_cast<float>((ann.endSec - ann.startSec) * 1000.0));
            } else if (ann.kind == "image" && imageCache && !ann.imagePath.empty()) {
                try {
                    CachedImage image =
                        imageCache->GetOrLoad(gpu.device.Get(), ann.imagePath, LoadImagePixels);
                    const float anim[2] = {0.0f, 0.0f};
                    const float mb[4] = {0.0f, 0.0f, 0.0f, 0.0f};
                    const float dstAspect =
                        quadPx[1] > 0.0f ? quadPx[0] / quadPx[1] : aspect;
                    DrawImageIn(pass, image.srv.Get(), image.width, image.height, dst, quadPx, 0.0f,
                                dstAspect, anim, mb);
                } catch (const std::exception&) {
                }
            } else if (ann.kind == "figure") {
                const uint32_t spriteW = 256;
                const uint32_t spriteH = static_cast<uint32_t>(
                    std::clamp(std::round(quadPx[1] > 0.0f ? 256.0f * quadPx[1] / quadPx[0] : 128.0f),
                               24.0f, 512.0f));
                const std::vector<uint8_t> pixels = RasterizeFigureArrow(ann, spriteW, spriteH);
                const auto srv =
                    RgbaSrv(gpu.device.Get(), pixels.data(), spriteW, spriteH);
                const float anim[2] = {0.0f, 0.0f};
                const float mb[4] = {0.0f, 0.0f, 0.0f, 0.0f};
                const float dstAspect =
                    quadPx[1] > 0.0f ? quadPx[0] / quadPx[1] : aspect;
                DrawImageIn(pass, srv.Get(), spriteW, spriteH, dst, quadPx, 0.0f, dstAspect, anim,
                            mb);
            } else if (ann.kind == "blur" && targets.annCopySrv) {
                float blurDst[4] = {dst[0], dst[1], dst[2], dst[3]};
                if (!ann.frameSpace) {
                    const float uSpan = std::max(layout.zoomSrc[2] - layout.zoomSrc[0], 1e-5f);
                    const float vSpan = std::max(layout.zoomSrc[3] - layout.zoomSrc[1], 1e-5f);
                    const float nx = (ann.x - layout.zoomSrc[0]) / uSpan;
                    const float ny = (ann.y - layout.zoomSrc[1]) / vSpan;
                    blurDst[0] = layout.screenDst[0] + nx * layout.screenDst[2];
                    blurDst[1] = layout.screenDst[1] + ny * layout.screenDst[3];
                    blurDst[2] = (ann.w / uSpan) * layout.screenDst[2];
                    blurDst[3] = (ann.h / vSpan) * layout.screenDst[3];
                }
                if (blurDst[2] <= 0.0f || blurDst[3] <= 0.0f) continue;
                LayerCB cb = {};
                std::memcpy(cb.dst, blurDst, sizeof(cb.dst));
                cb.quadPx[0] = blurDst[2] * static_cast<float>(size.w);
                cb.quadPx[1] = blurDst[3] * static_cast<float>(size.h);
                cb.mode = 10.0f;
                const bool isBlur = !ann.blurMosaic;
                cb.fx[0] = isBlur ? 1.0f : 0.0f;
                cb.fx[1] = std::max(1.0f, ann.blurAmount);
                cb.fx[2] = ann.blurOval ? 1.0f : 0.0f;
                cb.fx[3] = isBlur ? 0.0f : 1.0f;
                if (ann.blurColor == "black") {
                    cb.color[0] = 0.0f;
                    cb.color[1] = 0.0f;
                    cb.color[2] = 0.0f;
                } else {
                    cb.color[0] = 1.0f;
                    cb.color[1] = 1.0f;
                    cb.color[2] = 1.0f;
                }
                cb.color[3] = 1.0f;
                ID3D11ShaderResourceView* srvs[1] = {targets.annCopySrv.Get()};
                pass.ctx->PSSetShaderResources(2, 1, srvs);
                DrawLayer(pass, cb);
            }
        }
    }

    if (cursor.visible && cursorSprite.srv && cursorSprite.width && cursorSprite.height) {
        CursorPlacement placement;
        placement.tilted = false;
        placement.center[0] = cursor.x;
        placement.center[1] = cursor.y;
        DrawCursorSprite(pass, placement, cursor.sizePx, cursor.opacity, cursorSprite.srv,
                         cursorSprite.width, cursorSprite.height, cursorSprite.hotspot,
                         cursor.clip, static_cast<float>(size.w), static_cast<float>(size.h),
                         nullptr);
    }

    gpu.context->OMSetRenderTargets(0, nullptr, nullptr);
    ID3D11ShaderResourceView* none[2] = {nullptr, nullptr};
    gpu.context->PSSetShaderResources(0, 2, none);
    gpu.context->CopyResource(targets.staging.Get(), targets.rt.Get());

    D3D11_MAPPED_SUBRESOURCE mapped = {};
    if (FAILED(gpu.context->Map(targets.staging.Get(), 0, D3D11_MAP_READ, 0, &mapped))) return false;
    const size_t rowBytes = static_cast<size_t>(size.w) * 4;
    out.resize(rowBytes * size.h);
    for (uint32_t y = 0; y < size.h; ++y) {
        memcpy(out.data() + static_cast<size_t>(y) * rowBytes,
               static_cast<const uint8_t*>(mapped.pData) + static_cast<size_t>(y) * mapped.RowPitch,
               rowBytes);
    }
    gpu.context->Unmap(targets.staging.Get(), 0);
    return true;
}

namespace {
void PublishComposition(LiveState& state, Gpu& gpu, CompositorShaders& shaders,
                        CoreStates& states, Decoder& screen, Decoder* webcam,
                        FrameSize size, Targets& targets, Nv12SrvCache& cache,
                        ImageCache* imageCache, WebcamEffectState* webcamFx,
                        TextRasterizer* textRasterizer,
                        TextAnnotationCache* textCache, const PreviewLayout& layout,
                        const CursorDrawState& cursor,
                        const CursorSpriteResource& cursorSprite, SharedRing* sharedRing,
                        int clipIndex, double sourceTimeSec) {
    std::vector<uint8_t> rgba;
    if (!RenderComposedRgba(gpu, shaders, states, screen, webcam, size.w, size.h, targets, cache,
                            imageCache, webcamFx, textRasterizer, textCache, layout, cursor,
                            cursorSprite, rgba)) {
        return;
    }
    const uint64_t gen = state.PublishFrame(size.w, size.h, rgba);
    if (sharedRing && state.SharedFramesEnabled()) {
        uint32_t slot = 0;
        if (state.ClaimSharedSlot(kRingSlots, &slot)) {
            try {
                const uint64_t handle = sharedRing->Write(slot, targets.rt.Get(), size.w, size.h);
                SharedFrame frame;
                frame.gen = gen;
                frame.slot = slot;
                frame.handle = handle;
                frame.width = size.w;
                frame.height = size.h;
                frame.clipIndex = static_cast<uint32_t>(std::max(0, clipIndex));
                frame.sourceTimeSec = sourceTimeSec;
                state.PublishSharedFrame(frame);
            } catch (const std::exception&) {
                state.SetSharedFrames(false);
            }
        }
    }
}

} // namespace
#endif

LiveView::LiveView(uint32_t width, uint32_t height, const std::string& screenPath,
                   const std::string& webcamPath, const std::string& cursorPath) {
    state_.SetRect(width, height);
    thread_ = std::thread([this, screenPath, webcamPath, cursorPath]() {
        ThreadMain(screenPath, webcamPath, cursorPath);
    });
}

LiveView::~LiveView() { Stop(); }

void LiveView::Stop() {
    state_.RequestStop();
    if (thread_.joinable()) thread_.join();
    stopped_.store(true, std::memory_order_relaxed);
}

void LiveView::ThreadMain(std::string screenPath, std::string webcamPath,
                          std::string cursorPath) {
    (void)cursorPath;
#ifdef WINDOWREC_BRIDGE_FFMPEG
    try {
        Gpu gpu = Gpu::CreateAuto(false);
        CompositorShaders shaders = CreatePreviewShadersFromDxbc(gpu.device.Get());
        CoreStates states = MakeCoreStates(gpu.device.Get());
        Nv12SrvCache cache(gpu.device.Get(), gpu.context.Get());
        ImageCache imageCache;
        WebcamEffectState webcamFx;
        TextRasterizer textRasterizer;
        TextAnnotationCache textCache;
        std::unique_ptr<SharedRing> sharedRing;
        uint32_t cursorW = 0, cursorH = 0;
        float cursorHot[2] = {0.12f, 0.10f};
        auto cursorSrv = MakeArrowCursorSpriteSrv(gpu.device.Get(), &cursorW, &cursorH, cursorHot);
        CursorSpriteResource cursorSprite;
        cursorSprite.srv = cursorSrv.Get();
        cursorSprite.width = cursorW;
        cursorSprite.height = cursorH;
        cursorSprite.hotspot[0] = cursorHot[0];
        cursorSprite.hotspot[1] = cursorHot[1];

        auto screen = Decoder::Open(screenPath, gpu);
        std::unique_ptr<Decoder> webcam;
        if (!webcamPath.empty() && webcamPath != screenPath) {
            try {
                webcam = Decoder::Open(webcamPath, gpu);
            } catch (...) {
                webcam.reset();
            }
        }

        FrameSize size;
        Targets targets;
        SceneConfig sceneConfig;
        bool haveTargets = false;
        bool haveFrame = false;
        bool playingWas = true;
        float webcamOffset = 0.0f;
        int activeClipIndex = 0;
        std::string activeCursorPath =
            cursorPath.empty() ? screenPath + ".cursor.json" : cursorPath;

        auto openActiveClip = [&](const std::string& screenNew, const std::string& webcamNew,
                                  double offset, double sourceTime, int clipIndex) {
            activeClipIndex = clipIndex;
            activeCursorPath = screenNew + ".cursor.json";
            try {
                screen = Decoder::Open(screenNew, gpu);
                webcam.reset();
                if (!webcamNew.empty() && webcamNew != screenNew) {
                    try {
                        webcam = Decoder::Open(webcamNew, gpu);
                    } catch (...) {
                        webcam.reset();
                    }
                }
                webcamOffset = static_cast<float>(offset);
                screen->SeekTo(std::max(0.0, sourceTime));
                if (webcam) webcam->SeekTo(std::max(0.0, sourceTime - offset));
                cache.Clear();
                haveFrame = false;
            } catch (const std::exception& e) {
                state_.SetFatalError(e.what());
            }
        };

        while (!state_.StopRequested()) {
            if (state_.SharedFramesEnabled() && !sharedRing &&
                gpu.backend == Backend::Hardware) {
                try {
                    sharedRing = std::make_unique<SharedRing>(gpu);
                } catch (const std::exception&) {
                    sharedRing.reset();
                }
            }
            if (auto clip = state_.TakeActiveClip()) {
                openActiveClip(clip->screenPath, clip->webcamPath, clip->webcamOffsetSec,
                               clip->sourceTimeSec, static_cast<int>(clip->clipIndex));
            }
            if (auto sceneJson = state_.TakeSceneIfDirty()) {
                sceneConfig = ParseSceneConfig(*sceneJson);
            }

            const auto rect = state_.Rect();
            const auto normalized = NormalizeRenderSize(rect.first, rect.second);
            const FrameSize next{normalized.first, normalized.second};
            bool resized = false;
            if (!haveTargets || next != size) {
                targets = MakeTargets(gpu.device.Get(), next.w, next.h);
                size = next;
                haveTargets = true;
                resized = true;
                cache.Clear();
            }

            bool seeked = false;
            if (auto requested = state_.TakeRequestedTime()) {
                screen->SeekTo(*requested);
                if (webcam) webcam->SeekTo(std::max(0.0, *requested - webcamOffset));
                seeked = true;
            }

            const bool playing = state_.Playing();
            bool advanced = false;
            if (playing) {
                AVFrame* frame = screen->Next();
                if (!frame) {
                    screen->Rewind();
                    frame = screen->Next();
                }
                if (webcam) {
                    AVFrame* wf = webcam->Next();
                    if (!wf) {
                        webcam->Rewind();
                        webcam->Next();
                    }
                }
                advanced = frame != nullptr;
            }
            if (!playing && playingWas) {
                advanced = true; // transition pause: publish current frame once
            }
            playingWas = playing;

            const bool republish = state_.ConsumeRepublish();
            const bool shouldCompose =
                haveTargets && screen && (resized || seeked || advanced || republish || !haveFrame);
            if (shouldCompose) {
                const double sourceTime = screen ? screen->CurTimeSec() : 0.0;
                const PreviewLayout layout = ResolvePreviewLayout(
                    sceneConfig, size.w, size.h, activeClipIndex, sourceTime);
                CursorDrawState cursorState;
                if (sceneConfig.cursorShow && screen) {
                    float cx = 0.0f, cy = 0.0f, opacity = 1.0f;
                    if (SampleCursor(activeCursorPath, screen->CurTimeSec(),
                                     sceneConfig.cursorAutoHide, &cx, &cy, &opacity)) {
                        cursorState.visible = true;
                        const float uSpan = std::max(layout.zoomSrc[2] - layout.zoomSrc[0], 1e-5f);
                        const float vSpan = std::max(layout.zoomSrc[3] - layout.zoomSrc[1], 1e-5f);
                        const float nx = (cx - layout.zoomSrc[0]) / uSpan;
                        const float ny = (cy - layout.zoomSrc[1]) / vSpan;
                        cursorState.x = layout.screenDst[0] + nx * layout.screenDst[2];
                        cursorState.y = layout.screenDst[1] + ny * layout.screenDst[3];
                        cursorState.opacity = opacity;
                        cursorState.sizePx =
                            (34.0f / 1080.0f) * static_cast<float>(size.h) * sceneConfig.cursorSize;
                        std::copy(layout.screenDst, layout.screenDst + 4, cursorState.clip);
                    }
                }
                PublishComposition(state_, gpu, shaders, states, *screen, webcam.get(), size,
                                   targets, cache, &imageCache, &webcamFx, &textRasterizer,
                                   &textCache, layout, cursorState, cursorSprite, sharedRing.get(),
                                   activeClipIndex, sourceTime);
                if (state_.CurrentGen() > 0) haveFrame = true;
            }

            std::this_thread::sleep_for(playing ? 8ms : 16ms);
        }
    } catch (const std::exception& e) {
        state_.SetFatalError(e.what());
    } catch (...) {
        state_.SetFatalError("live render thread failed");
    }
#else
    (void)screenPath;
    (void)webcamPath;
    state_.SetFatalError("native live preview was built without FFmpeg (set FFMPEG_DIR)");
#endif
}

} // namespace windowrec
