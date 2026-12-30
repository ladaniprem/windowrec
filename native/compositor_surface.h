#pragma once

#include <cstdint>
#include <unordered_map>
#include <unordered_set>
#include <utility>

#include <d3d11.h>
#include <wrl/client.h>

struct AVFrame;

namespace windowrec {

struct Nv12SrvPair {
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> y;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> uv;
};

// Private copy of decoder surfaces with Y/UV shader-resource views, keyed by the
// decoder texture pointer. A hit only counts while the cached destination still
// matches the source's width/height/format; every call re-copies the current
// slice into the destination so the decoder cannot take it back mid-frame.
// Tracks which Y views last carried full-range (AVCOL_RANGE_JPEG) frames.
class Nv12SrvCache {
public:
    Nv12SrvCache(ID3D11Device* device, ID3D11DeviceContext* context);

    // Copies the frame's texture subresource into the cached copy and returns
    // its Y/UV views. Throws std::runtime_error if the frame has no texture.
    Nv12SrvPair Nv12Srvs(const AVFrame* frame);

    // Actual decoder texture dimensions (macroblocks aligned: 1080 -> 1088).
    std::pair<uint32_t, uint32_t> TexDims(const AVFrame* frame) const;

    // Whether the given Y view belongs to the full-range set.
    bool IsFullRange(ID3D11ShaderResourceView* y) const;
    bool IsFullRange(const Microsoft::WRL::ComPtr<ID3D11ShaderResourceView>& y) const {
        return IsFullRange(y.Get());
    }

    void Clear();

private:
    struct Entry {
        Microsoft::WRL::ComPtr<ID3D11Texture2D> dst;
        Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> y;
        Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> uv;
    };

    Microsoft::WRL::ComPtr<ID3D11Device> device_;
    Microsoft::WRL::ComPtr<ID3D11DeviceContext> context_;
    std::unordered_map<uintptr_t, Entry> cache_;
    std::unordered_set<uintptr_t> fullRangeSrvs_;
};

// Composition state: main RT, full viewport, layer shaders, premultiplied blend
// (no clear; also used to resume after blur passes). Null shaders are allowed
// by D3D11 and are useful for tests.
void BindComposeState(ID3D11DeviceContext* context, ID3D11RenderTargetView* rtv, float width,
                      float height, ID3D11VertexShader* vs, ID3D11PixelShader* ps,
                      ID3D11SamplerState* sampler, ID3D11BlendState* blend);

// bind_compose_state + clear the render target to `clear`.
void BeginCompose(ID3D11DeviceContext* context, ID3D11RenderTargetView* rtv, float width,
                  float height, ID3D11VertexShader* vs, ID3D11PixelShader* ps,
                  ID3D11SamplerState* sampler, ID3D11BlendState* blend,
                  const float clear[4]);

} // namespace windowrec
