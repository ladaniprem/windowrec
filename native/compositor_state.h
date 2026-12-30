#pragma once

#include <array>
#include <cstddef>
#include <cstdint>

#include <d3d11.h>
#include <wrl/client.h>

#include "d3d_windows.h"

namespace windowrec {

constexpr size_t kLayerCBBytes = 176;
constexpr size_t kFxContextBytes = 208;
constexpr size_t kFxParamsBufferBytes = 32 * 16;
constexpr size_t kMaxFxClicks = 4;

// Per-layer constant block, matching the HLSL cbuffer Layer (b0) and the Rust
// LayerCB layout (16-byte-aligned f32 fields).
struct LayerCB {
    float dst[4];
    float src[4];
    float quadPx[2];
    float radiusPx;
    float mode;
    float color[4];
    float fx[4];
    float srcPrev[4];
    float dstPrev[4];
    float mb[4];
    float trailA[4];
    float trailB[4];
    float trailMb[4];

    // Model layers (cursor 15, click impact 16, device 17, glass lens 19) use
    // the ps_main_models shader variant.
    bool NeedsModels() const {
        return (mode > 14.5f && mode < 17.5f) || (mode > 18.5f && mode < 19.5f);
    }
};

static_assert(sizeof(LayerCB) == kLayerCBBytes, "LayerCB must be 176 bytes");

// Shader-fx context constant block (b2), matching HLSL FxContext and Rust.
struct FxContext {
    float resolution[2];
    float time;
    float aspect;
    float region[4];
    float cursor[4];
    float clicks[kMaxFxClicks][4];
    float footage[4];
    float camera[4];
    float footageCorners[2][4];
    float footageAspect;
    float footageWarp;
    float pad[2];
    float image[4];
};

static_assert(sizeof(FxContext) == kFxContextBytes, "FxContext must be 208 bytes");

// Size-independent D3D11 state/resources created once in Compositor::new_inner:
// linear clamp sampler, per-layer constant buffer, shader-fx ctx/params
// constant buffers, immutable limited/full range `Source` buffers (b1),
// premultiplied/none/additive blend states and the scissor rasterizer state.
struct CoreStates {
    Microsoft::WRL::ComPtr<ID3D11SamplerState> sampler;
    Microsoft::WRL::ComPtr<ID3D11Buffer> cbuf;
    Microsoft::WRL::ComPtr<ID3D11Buffer> shaderFxCb;
    Microsoft::WRL::ComPtr<ID3D11Buffer> shaderFxParamsCb;
    std::array<Microsoft::WRL::ComPtr<ID3D11Buffer>, 2> rangeCb;
    Microsoft::WRL::ComPtr<ID3D11BlendState> blend;
    Microsoft::WRL::ComPtr<ID3D11BlendState> blendNone;
    Microsoft::WRL::ComPtr<ID3D11BlendState> blendAdd;
    Microsoft::WRL::ComPtr<ID3D11RasterizerState> rsScissor;
};

// Creates all CoreStates on `device`; throws std::runtime_error on failure.
CoreStates MakeCoreStates(ID3D11Device* device);

// Maps `buffer` with WRITE_DISCARD and copies `size` bytes from `data`.
// Returns false if Map fails; mirrors the Rust upload_bytes helper.
bool UploadBytes(ID3D11DeviceContext* ctx, ID3D11Buffer* buffer, const void* data, size_t size);

// Typed convenience wrappers for the constant buffers.
bool UploadLayerCB(ID3D11DeviceContext* ctx, ID3D11Buffer* buffer, const LayerCB& cb);
bool UploadFxContext(ID3D11DeviceContext* ctx, ID3D11Buffer* buffer, const FxContext& cb);

} // namespace windowrec
