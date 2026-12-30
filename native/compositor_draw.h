#pragma once

#include <array>
#include <cstdint>

#include <d3d11.h>
#include <wrl/client.h>

#include "compositor_state.h"
#include "compositor_surface.h"

namespace windowrec {

// Pointers to the compositor's size-independent resources needed by the draw
// passes (mirrors the fields of Compositor used by fs_pass/draw_layer/draw_video).
struct ComposePass {
    ID3D11Device* device = nullptr;
    ID3D11DeviceContext* ctx = nullptr;
    ID3D11RenderTargetView* mainRtv = nullptr;
    uint32_t renderW = 0;
    uint32_t renderH = 0;
    ID3D11Buffer* layerCb = nullptr;
    ID3D11Buffer* rangeCb[2] = {nullptr, nullptr};
    ID3D11VertexShader* vsMain = nullptr;
    ID3D11VertexShader* vsFs = nullptr;
    ID3D11PixelShader* psMain = nullptr;
    ID3D11PixelShader* psModels = nullptr;
    ID3D11PixelShader* psKawaseDown = nullptr;
    ID3D11PixelShader* psKawaseUp = nullptr;
    ID3D11PixelShader* psY = nullptr;
    ID3D11PixelShader* psUv = nullptr;
    ID3D11PixelShader* psTex = nullptr;
    ID3D11SamplerState* sampler = nullptr;
    ID3D11BlendState* blend = nullptr;
    ID3D11BlendState* blendNone = nullptr;
    ID3D11BlendState* blendAdd = nullptr;
    Nv12SrvCache* srvCache = nullptr;
};

// background_blur_steps: amount 0..1 -> (levels 1..3, per-pass offset), false at
// amount <= 0.001. RADIUS_AT_FULL = 2 * 8 * 2.2; 0.5 -> 3 levels, offset 2.2.
bool BackgroundBlurSteps(float amount, int* levels, float* offset);

// Maps the LayerCB constant buffer with WRITE_DISCARD, copies `cb`, binds it at
// b0 for both VS and PS. Throws std::runtime_error if Map fails.
void UploadCb(ComposePass& pass, const LayerCB& cb);

// Generic full-screen pass (single triangle): srv -> rtv via `ps`, with fx in
// LayerCB.fx. Binds blend-none, VS fs, viewport w x h, draws 3, unbinds SRV 0.
void FsPass(ComposePass& pass, ID3D11RenderTargetView* rtv, ID3D11ShaderResourceView* srv,
            ID3D11PixelShader* ps, uint32_t w, uint32_t h, const float fx[4]);

// Draws a layer quad with uploaded cb; selects psModels when cb.NeedsModels().
void DrawLayer(ComposePass& pass, const LayerCB& cb);

// NV12 video layer: binds Y/UV at t0/t1, selects Source range cbuffer at b1
// (full-range Y views from srvCache), then draws the layer.
void DrawVideo(ComposePass& pass, const LayerCB& cb, ID3D11ShaderResourceView* srvY,
               ID3D11ShaderResourceView* srvUv);

// Flat colour layer (background).
void DrawSolid(ComposePass& pass, const LayerCB& cb);

// Dual-Kawase background blur: assumes the screen is already drawn full-screen
// in rtRtv. Down chain rt -> half -> q -> e then up chain e -> q -> half -> rt,
// truncated to background_blur_steps(amount). Result is left in rtRtv.
void BlurBg(ComposePass& pass, uint32_t renderW, uint32_t renderH, float amount,
            ID3D11RenderTargetView* rtRtv, ID3D11ShaderResourceView* rtSrv,
            ID3D11RenderTargetView* halfRtv, ID3D11ShaderResourceView* halfSrv,
            ID3D11RenderTargetView* qRtv, ID3D11ShaderResourceView* qSrv,
            ID3D11RenderTargetView* eRtv, ID3D11ShaderResourceView* eSrv);

// Begins an image-cache frame: first entry this frame gets tick+1 and is
// protected (tick >= frameStart).
inline void BeginImageFrame(uint64_t* imgTick, uint64_t* imgFrameStart) {
    *imgFrameStart = *imgTick + 1;
}

} // namespace windowrec
