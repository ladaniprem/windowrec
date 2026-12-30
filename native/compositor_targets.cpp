#include "compositor_targets.h"

#include <algorithm>
#include <stdexcept>
#include <string>

namespace windowrec {
namespace {

void CheckHr(HRESULT hr, const char* what) {
    if (FAILED(hr)) {
        throw std::runtime_error(std::string(what) + " (HRESULT " +
                                 std::to_string(static_cast<unsigned>(hr)) + ")");
    }
}

D3D11_TEXTURE2D_DESC RgbaDesc(uint32_t w, uint32_t h) {
    D3D11_TEXTURE2D_DESC d = {};
    d.Width = w;
    d.Height = h;
    d.MipLevels = 1;
    d.ArraySize = 1;
    d.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    d.SampleDesc.Count = 1;
    d.SampleDesc.Quality = 0;
    d.Usage = D3D11_USAGE_DEFAULT;
    d.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
    d.CPUAccessFlags = 0;
    d.MiscFlags = 0;
    return d;
}

struct RgbaViews {
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rtv;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
};

RgbaViews MakeRgbaViews(ID3D11Device* device, uint32_t w, uint32_t h) {
    const D3D11_TEXTURE2D_DESC desc = RgbaDesc(w, h);
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    CheckHr(device->CreateTexture2D(&desc, nullptr, tex.GetAddressOf()), "CreateTexture2D RGBA");
    RgbaViews views;
    CheckHr(device->CreateRenderTargetView(tex.Get(), nullptr, views.rtv.GetAddressOf()),
            "CreateRenderTargetView RGBA");
    CheckHr(device->CreateShaderResourceView(tex.Get(), nullptr, views.srv.GetAddressOf()),
            "CreateShaderResourceView RGBA");
    return views;
}

} // namespace

std::pair<uint32_t, uint32_t> NormalizeRenderSize(uint32_t w, uint32_t h) {
    return {((std::max(w, 2u) + 1u) & ~1u), ((std::max(h, 2u) + 1u) & ~1u)};
}

RgbaTarget MakeRgbaTarget(ID3D11Device* device, uint32_t w, uint32_t h, bool withMips) {
    D3D11_TEXTURE2D_DESC desc = RgbaDesc(w, h);
    if (withMips) {
        desc.MipLevels = 0;
        desc.MiscFlags = D3D11_RESOURCE_MISC_GENERATE_MIPS;
    }
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    CheckHr(device->CreateTexture2D(&desc, nullptr, tex.GetAddressOf()), "CreateTexture2D RGBA");
    RgbaTarget target;
    CheckHr(device->CreateRenderTargetView(tex.Get(), nullptr, target.rtv.GetAddressOf()),
            "CreateRenderTargetView RGBA");
    CheckHr(device->CreateShaderResourceView(tex.Get(), nullptr, target.srv.GetAddressOf()),
            "CreateShaderResourceView RGBA");
    target.width = w;
    target.height = h;
    return target;
}

Targets MakeTargets(ID3D11Device* device, uint32_t outW, uint32_t outH) {
    Targets t;

    // Main RGBA8 render target (video's native gamma).
    const D3D11_TEXTURE2D_DESC td = RgbaDesc(outW, outH);
    CheckHr(device->CreateTexture2D(&td, nullptr, t.rt.GetAddressOf()), "CreateTexture2D rt");
    CheckHr(device->CreateRenderTargetView(t.rt.Get(), nullptr, t.rtv.GetAddressOf()),
            "CreateRenderTargetView rt");
    CheckHr(device->CreateShaderResourceView(t.rt.Get(), nullptr, t.rtSrv.GetAddressOf()),
            "CreateShaderResourceView rt");

    // CPU staging for PNG readback.
    D3D11_TEXTURE2D_DESC stagingDesc = td;
    stagingDesc.Usage = D3D11_USAGE_STAGING;
    stagingDesc.BindFlags = 0;
    stagingDesc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
    CheckHr(device->CreateTexture2D(&stagingDesc, nullptr, t.staging.GetAddressOf()),
            "CreateTexture2D staging");

    // Simple NV12 RT (ArraySize=1: NV12 + RT is only accepted non-array here).
    // The RGB->NV12 conversion renders here, then GPU->GPU copies to the encoder pool.
    D3D11_TEXTURE2D_DESC nvDesc = {};
    nvDesc.Width = outW;
    nvDesc.Height = outH;
    nvDesc.MipLevels = 1;
    nvDesc.ArraySize = 1;
    nvDesc.Format = DXGI_FORMAT_NV12;
    nvDesc.SampleDesc.Count = 1;
    nvDesc.Usage = D3D11_USAGE_DEFAULT;
    nvDesc.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
    CheckHr(device->CreateTexture2D(&nvDesc, nullptr, t.nv12.GetAddressOf()),
            "CreateTexture2D NV12");
    auto mkRtv = [&](DXGI_FORMAT fmt) {
        D3D11_RENDER_TARGET_VIEW_DESC d = {};
        d.Format = fmt;
        d.ViewDimension = D3D11_RTV_DIMENSION_TEXTURE2D;
        d.Texture2D.MipSlice = 0;
        return d;
    };
    const D3D11_RENDER_TARGET_VIEW_DESC yDesc = mkRtv(DXGI_FORMAT_R8_UNORM);
    const D3D11_RENDER_TARGET_VIEW_DESC uvDesc = mkRtv(DXGI_FORMAT_R8G8_UNORM);
    CheckHr(device->CreateRenderTargetView(t.nv12.Get(), &yDesc, t.rtvY.GetAddressOf()),
            "CreateRenderTargetView NV12 Y");
    CheckHr(device->CreateRenderTargetView(t.nv12.Get(), &uvDesc, t.rtvUv.GetAddressOf()),
            "CreateRenderTargetView NV12 UV");

    // Dual-Kawase pyramid derived from render size (not fixed from 1080p), so
    // the effective blur radius does not change with output format.
    const uint32_t halfW = std::max(outW / 2, 1u);
    const uint32_t halfH = std::max(outH / 2, 1u);
    {
        RgbaViews a = MakeRgbaViews(device, halfW, halfH);
        t.halfARtv = a.rtv;
        t.halfASrv = a.srv;
    }
    {
        RgbaViews b = MakeRgbaViews(device, halfW, halfH);
        t.halfBRtv = b.rtv;
        t.halfBSrv = b.srv;
    }
    {
        RgbaViews q = MakeRgbaViews(device, std::max(halfW / 2, 1u), std::max(halfH / 2, 1u));
        t.qRtv = q.rtv;
        t.qSrv = q.srv;
    }
    {
        RgbaViews e = MakeRgbaViews(device, std::max(halfW / 4, 1u), std::max(halfH / 4, 1u));
        t.eRtv = e.rtv;
        t.eSrv = e.srv;
    }
    {
        RgbaViews trail = MakeRgbaViews(device, outW, outH);
        t.trailRtv = trail.rtv;
        t.trailSrv = trail.srv;
    }

    // Full-resolution RGBA accumulator for motion blur supersampling.
    const D3D11_TEXTURE2D_DESC ad = RgbaDesc(outW, outH);
    CheckHr(device->CreateTexture2D(&ad, nullptr, t.accum.GetAddressOf()),
            "CreateTexture2D accum");
    CheckHr(device->CreateRenderTargetView(t.accum.Get(), nullptr, t.accumRtv.GetAddressOf()),
            "CreateRenderTargetView accum");
    CheckHr(device->CreateShaderResourceView(t.accum.Get(), nullptr, t.accumSrv.GetAddressOf()),
            "CreateShaderResourceView accum");

    // Working copy for blur annotations. Full mip chain (MipLevels: 0) supplies
    // the blur: sampling a lower level gives true smoothing at constant cost.
    D3D11_TEXTURE2D_DESC annDesc = ad;
    annDesc.MipLevels = 0;
    annDesc.MiscFlags = D3D11_RESOURCE_MISC_GENERATE_MIPS;
    CheckHr(device->CreateTexture2D(&annDesc, nullptr, t.annCopy.GetAddressOf()),
            "CreateTexture2D ann_copy");
    CheckHr(device->CreateShaderResourceView(t.annCopy.Get(), nullptr, t.annCopySrv.GetAddressOf()),
            "CreateShaderResourceView ann_copy");
    return t;
}

} // namespace windowrec
