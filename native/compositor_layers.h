#pragma once

#include <cstddef>
#include <cstdint>

#include <d3d11.h>
#include <wrl/client.h>

#include "compositor_draw.h"
#include "compositor_state.h"
#include "compositor_targets.h"

namespace windowrec {

// Transparent text layer cache: render target + SRV at the render size, created
// lazily for the first frame that carries a text-targeted shader effect.
struct TextLayer {
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
    uint32_t width = 0;
    uint32_t height = 0;
};

// Ensures `cache` holds a render-size RGBA8 texture with RTV/SRV. Throws
// std::runtime_error on D3D failure.
void EnsureTextLayer(ID3D11Device* device, uint32_t width, uint32_t height, TextLayer& cache);

// Cover-fit UV crop for an image of iw x ih filling a rect of outputAspect:
// keeps proportions, cropping the excess axis (mirrors draw_image_in).
void ImageCoverUv(float imageWidth, float imageHeight, float outputAspect, float uv[4]);

// Draws an image layer (mode 6) with cover-fit UV crop, optional rounded
// radius, and caller-computed wallpaper motion slots (anim in fx.zw, mb block).
void DrawImageIn(ComposePass& pass, ID3D11ShaderResourceView* srv, uint32_t imageW,
                 uint32_t imageH, const float dst[4], const float quadPx[2], float radiusPx,
                 float outputAspect, const float anim[2], const float mb[4]);

// draw_image_bg: full-output image layer.
void DrawImageBg(ComposePass& pass, ID3D11ShaderResourceView* srv, uint32_t imageW,
                 uint32_t imageH, float outputAspect, const float anim[2], const float mb[4]);

// One shader-effect pass over dst (main RT or text layer): uploads ctx/params
// cbuffers, copies dst into annCopy, draws a full-screen triangle with the
// effect's VS/PS (t0=ann_copy, t4=footage, t5=image, s1 sampler, b2=b3), unbinds,
// then rebinds the main compose state. Returns false if a cbuffer upload fails
// (mirrors the Rust early return); image dims apply FxContext::with_image.
bool ApplyShaderEffect(ComposePass& pass, ID3D11Texture2D* dstTex, ID3D11RenderTargetView* dstRtv,
                       ID3D11VertexShader* vs, ID3D11PixelShader* ps, FxContext cb,
                       const void* paramsBytes, size_t paramsByteCount, ID3D11Buffer* fxContextCb,
                       ID3D11Buffer* fxParamsCb, ID3D11Texture2D* annCopy,
                       ID3D11ShaderResourceView* annCopySrv,
                       ID3D11ShaderResourceView* footageSrv, ID3D11ShaderResourceView* imageSrv,
                       uint32_t imageW, uint32_t imageH);

} // namespace windowrec
