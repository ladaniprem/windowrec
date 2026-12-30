#ifndef __STDC_CONSTANT_MACROS
#define __STDC_CONSTANT_MACROS
#endif

#include "compositor_surface.h"

#include <cstring>
#include <stdexcept>
#include <string>

extern "C" {
#include <libavutil/frame.h>
#include <libavutil/pixfmt.h>
}

namespace windowrec {
namespace {

void CheckHr(HRESULT hr, const char* what) {
    if (FAILED(hr)) {
        throw std::runtime_error(std::string(what) + " (HRESULT " +
                                 std::to_string(static_cast<unsigned>(hr)) + ")");
    }
}

D3D11_TEXTURE2D_DESC TextureDesc(ID3D11Texture2D* tex) {
    D3D11_TEXTURE2D_DESC d = {};
    tex->GetDesc(&d);
    return d;
}

} // namespace

Nv12SrvCache::Nv12SrvCache(ID3D11Device* device, ID3D11DeviceContext* context)
    : device_(device), context_(context) {}

void Nv12SrvCache::Clear() {
    cache_.clear();
    fullRangeSrvs_.clear();
}

std::pair<uint32_t, uint32_t> Nv12SrvCache::TexDims(const AVFrame* frame) const {
    auto* tex = reinterpret_cast<ID3D11Texture2D*>(frame->data[0]);
    if (!tex) throw std::runtime_error("frame has no D3D11 texture");
    const D3D11_TEXTURE2D_DESC d = TextureDesc(tex);
    return {d.Width, d.Height};
}

bool Nv12SrvCache::IsFullRange(ID3D11ShaderResourceView* y) const {
    return fullRangeSrvs_.count(reinterpret_cast<uintptr_t>(y)) != 0;
}

Nv12SrvPair Nv12SrvCache::Nv12Srvs(const AVFrame* frame) {
    auto* src = reinterpret_cast<ID3D11Texture2D*>(frame->data[0]);
    if (!src) throw std::runtime_error("frame has no D3D11 texture");
    const uint32_t slice = static_cast<uint32_t>(reinterpret_cast<uintptr_t>(frame->data[1]));

    // Cache hit only while the cached destination still has the source's size
    // and format: a new texture can land on an old address after a mid-stream
    // resolution change, and a copy into a smaller destination is silently dropped.
    const D3D11_TEXTURE2D_DESC sd = TextureDesc(src);
    const uintptr_t key = reinterpret_cast<uintptr_t>(src);
    Entry* entry = nullptr;
    const auto found = cache_.find(key);
    if (found != cache_.end()) {
        const D3D11_TEXTURE2D_DESC dd = TextureDesc(found->second.dst.Get());
        if (dd.Width == sd.Width && dd.Height == sd.Height && dd.Format == sd.Format) {
            entry = &found->second;
        }
    }
    if (!entry) {
        D3D11_TEXTURE2D_DESC dd = {};
        dd.Width = sd.Width;
        dd.Height = sd.Height;
        dd.MipLevels = 1;
        dd.ArraySize = 1;
        dd.Format = sd.Format;
        dd.SampleDesc.Count = 1;
        dd.SampleDesc.Quality = 0;
        dd.Usage = D3D11_USAGE_DEFAULT;
        dd.BindFlags = D3D11_BIND_SHADER_RESOURCE;
        dd.CPUAccessFlags = 0;
        dd.MiscFlags = 0;
        Entry fresh;
        CheckHr(device_->CreateTexture2D(&dd, nullptr, fresh.dst.GetAddressOf()),
                "CreateTexture2D copy");
        auto mk = [&](DXGI_FORMAT fmt, Microsoft::WRL::ComPtr<ID3D11ShaderResourceView>& out) {
            D3D11_SHADER_RESOURCE_VIEW_DESC d = {};
            d.Format = fmt;
            d.ViewDimension = D3D11_SRV_DIMENSION_TEXTURE2D;
            d.Texture2D.MostDetailedMip = 0;
            d.Texture2D.MipLevels = 1;
            CheckHr(device_->CreateShaderResourceView(fresh.dst.Get(), &d, out.GetAddressOf()),
                    "CreateShaderResourceView NV12");
        };
        mk(DXGI_FORMAT_R8_UNORM, fresh.y);
        mk(DXGI_FORMAT_R8G8_UNORM, fresh.uv);
        entry = &cache_.insert_or_assign(key, std::move(fresh)).first->second;
    }

    // CopySubresourceRegion is ordered against the draws that follow on the
    // immediate context; destination takes only BIND_SHADER_RESOURCE.
    context_->CopySubresourceRegion(entry->dst.Get(), 0, 0, 0, 0, src, slice, nullptr);
    const uintptr_t yKey = reinterpret_cast<uintptr_t>(entry->y.Get());
    if (frame->color_range == AVCOL_RANGE_JPEG) {
        fullRangeSrvs_.insert(yKey);
    } else {
        fullRangeSrvs_.erase(yKey);
    }
    return {entry->y, entry->uv};
}

void BindComposeState(ID3D11DeviceContext* context, ID3D11RenderTargetView* rtv, float width,
                      float height, ID3D11VertexShader* vs, ID3D11PixelShader* ps,
                      ID3D11SamplerState* sampler, ID3D11BlendState* blend) {
    ID3D11RenderTargetView* rtvs[1] = {rtv};
    context->OMSetRenderTargets(1, rtvs, nullptr);
    D3D11_VIEWPORT vp = {};
    vp.TopLeftX = 0.0f;
    vp.TopLeftY = 0.0f;
    vp.Width = width;
    vp.Height = height;
    vp.MinDepth = 0.0f;
    vp.MaxDepth = 1.0f;
    context->RSSetViewports(1, &vp);
    context->VSSetShader(vs, nullptr, 0);
    context->PSSetShader(ps, nullptr, 0);
    ID3D11SamplerState* samplers[1] = {sampler};
    context->PSSetSamplers(0, 1, samplers);
    context->IASetPrimitiveTopology(D3D_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP);
    context->OMSetBlendState(blend, nullptr, 0xffffffff);
}

void BeginCompose(ID3D11DeviceContext* context, ID3D11RenderTargetView* rtv, float width,
                  float height, ID3D11VertexShader* vs, ID3D11PixelShader* ps,
                  ID3D11SamplerState* sampler, ID3D11BlendState* blend,
                  const float clear[4]) {
    BindComposeState(context, rtv, width, height, vs, ps, sampler, blend);
    context->ClearRenderTargetView(rtv, clear);
}

} // namespace windowrec
