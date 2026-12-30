#pragma once

#include <cstdint>
#include <functional>
#include <optional>
#include <vector>

#include <d3d11.h>
#include <wrl/client.h>

#include "compositor_draw.h"
#include "compositor_targets.h"

namespace windowrec {

// Export resize resources: intermediate RGBA target at the target size plus its
// own NV12 texture (both allocated once per size).
struct ResizeTarget {
    uint32_t w = 0;
    uint32_t h = 0;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> rgbaTex;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rgbaRtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> rgbaSrv;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> nv12;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> nv12RtvY;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> nv12RtvUv;
};

struct StagingTexture {
    uint32_t w = 0;
    uint32_t h = 0;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
};

// Size-cached output resources: resize target, RGBA live-readback staging and
// NV12 export-readback staging.
struct OutputState {
    ResizeTarget resize;
    StagingTexture liveStaging;
    StagingTexture nv12Staging;
};

struct Readback {
    uint32_t width = 0;
    uint32_t height = 0;
    std::vector<uint8_t> pixels; // RGBA8 tightly packed
};

// Renders the composed RT RGBA into our NV12 texture: Y at full resolution, UV
// at half resolution.
void RenderNv12(ComposePass& pass, ID3D11RenderTargetView* rtvY, ID3D11RenderTargetView* rtvUv,
                ID3D11ShaderResourceView* rtSrv, uint32_t width, uint32_t height);

// Allocates (once per size) the resize RGBA target + its own NV12 texture/views.
void EnsureResizeTarget(ComposePass& pass, OutputState& state, uint32_t w, uint32_t h);

// Bilinear full-frame resize of the composed RT into resize_target.rgba at
// targetW x targetH (ps_tex + sampler).
void BlitResized(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                 uint32_t targetW, uint32_t targetH);

// Reads the rendered frame resized to targetW x targetH. Rounds the GPU work up
// to even (NV12 constraint) but returns exactly targetW x targetH README pixels.
Readback ReadbackResized(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                         uint32_t targetW, uint32_t targetH);

// Direct RT -> staging readback at render resolution (no resize, no NV12).
Readback ReadbackDirect(ComposePass& pass, ID3D11Texture2D* rtTex, ID3D11Texture2D* stagingTex,
                        uint32_t renderW, uint32_t renderH);

// Renders the output NV12 at targetW x targetH and returns the compositor
// texture carrying it (main NV12 if target == render, else resize target NV12).
ID3D11Texture2D* Nv12Source(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                            ID3D11RenderTargetView* mainRtvY,
                            ID3D11RenderTargetView* mainRtvUv, ID3D11Texture2D* mainNv12,
                            uint32_t renderW, uint32_t renderH, uint32_t targetW, uint32_t targetH);

// rgb_to_nv12_scaled: produces NV12 at target size and copies GPU->GPU to the
// encoder surface `dstTex` subresource `slice`.
void RgbToNv12Scaled(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                     ID3D11RenderTargetView* mainRtvY, ID3D11RenderTargetView* mainRtvUv,
                     ID3D11Texture2D* mainNv12, uint32_t renderW, uint32_t renderH,
                     uint32_t targetW, uint32_t targetH, ID3D11Texture2D* dstTex, uint32_t slice);

// Software-encoder path: reads the output NV12 into system memory planes Y then
// UV, row by row respecting both pitches.
void ReadNv12Scaled(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                    ID3D11RenderTargetView* mainRtvY, ID3D11RenderTargetView* mainRtvUv,
                    ID3D11Texture2D* mainNv12, uint32_t renderW, uint32_t renderH,
                    uint32_t targetW, uint32_t targetH, uint8_t* dstY, size_t pitchY,
                    uint8_t* dstUV, size_t pitchUV);

// Temporal supersampling: runs composeAt(frame + (k+0.5)/n - 0.5) n times,
// accumulating each composed RT with 1/n weighted-additive blend, then copies
// the accumulator back into rtTex.
void ComposeFrameMb(ComposePass& pass, uint32_t n, uint32_t renderW, uint32_t renderH,
                    ID3D11Texture2D* rtTex, ID3D11ShaderResourceView* rtSrv,
                    ID3D11RenderTargetView* accumRtv, ID3D11Texture2D* accumTex,
                    const std::function<void(float)>& composeAt, uint32_t frame);

} // namespace windowrec
