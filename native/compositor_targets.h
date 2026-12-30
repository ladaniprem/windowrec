#pragma once

#include <cstdint>
#include <utility>

#include <d3d11.h>
#include <wrl/client.h>

#include "d3d_windows.h"

namespace windowrec {

// Normalizes a requested render size: round up to even (NV12 4:2:0), never
// below 2. Shared by construction and resize decisions.
std::pair<uint32_t, uint32_t> NormalizeRenderSize(uint32_t w, uint32_t h);

// Everything in the compositor sized to the render target: RGBA render target +
// views, CPU staging, simple NV12 conversion target + Y/UV views, half-res blur
// ping-pong, quarter/eighth Kawase chain, full-res trail target, full-res motion
// accumulator, and the mipmapped annotation copy.
struct Targets {
    Microsoft::WRL::ComPtr<ID3D11Texture2D> rt;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> rtSrv;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> staging;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> nv12;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rtvY;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rtvUv;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> halfARtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> halfASrv;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> halfBRtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> halfBSrv;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> qRtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> qSrv;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> eRtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> eSrv;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> annCopy;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> annCopySrv;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> accum;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> accumRtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> accumSrv;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> trailRtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> trailSrv;
};

// Allocates Targets for out_w x out_h (expected already normalized to even).
// Throws std::runtime_error on any D3D failure.
Targets MakeTargets(ID3D11Device* device, uint32_t outW, uint32_t outH);

// Reusable RGBA target with a render-target view and shader-resource view, for
// lazily allocated caches (DOF pyramid, footage copy, device/cursor model caches).
struct RgbaTarget {
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
    uint32_t width = 0;
    uint32_t height = 0;
};

// Creates an RGBA8 render-target + shader-resource pair at w x h. With
// `withMips`, allocates a full mip chain with GENERATE_MIPS.
RgbaTarget MakeRgbaTarget(ID3D11Device* device, uint32_t w, uint32_t h, bool withMips);

} // namespace windowrec
