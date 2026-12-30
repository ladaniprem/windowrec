#include "compositor_output.h"

#include <algorithm>
#include <cstring>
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

void SetViewport(ID3D11DeviceContext* ctx, float w, float h) {
    D3D11_VIEWPORT vp = {};
    vp.TopLeftX = 0.0f;
    vp.TopLeftY = 0.0f;
    vp.Width = w;
    vp.Height = h;
    vp.MinDepth = 0.0f;
    vp.MaxDepth = 1.0f;
    ctx->RSSetViewports(1, &vp);
}

D3D11_RENDER_TARGET_VIEW_DESC Nv12RtvDesc(DXGI_FORMAT fmt) {
    D3D11_RENDER_TARGET_VIEW_DESC d = {};
    d.Format = fmt;
    d.ViewDimension = D3D11_RTV_DIMENSION_TEXTURE2D;
    d.Texture2D.MipSlice = 0;
    return d;
}

void EnsureStaging(ComposePass& pass, StagingTexture& slot, uint32_t w, uint32_t h,
                   DXGI_FORMAT format) {
    if (slot.tex && slot.w == w && slot.h == h) return;
    D3D11_TEXTURE2D_DESC desc = {};
    desc.Width = w;
    desc.Height = h;
    desc.MipLevels = 1;
    desc.ArraySize = 1;
    desc.Format = format;
    desc.SampleDesc.Count = 1;
    desc.SampleDesc.Quality = 0;
    desc.Usage = D3D11_USAGE_STAGING;
    desc.BindFlags = 0;
    desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
    desc.MiscFlags = 0;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    CheckHr(pass.device->CreateTexture2D(&desc, nullptr, tex.GetAddressOf()),
            "CreateTexture2D staging");
    slot.tex = tex;
    slot.w = w;
    slot.h = h;
}

} // namespace

void RenderNv12(ComposePass& pass, ID3D11RenderTargetView* rtvY, ID3D11RenderTargetView* rtvUv,
                ID3D11ShaderResourceView* rtSrv, uint32_t width, uint32_t height) {
    ID3D11DeviceContext* ctx = pass.ctx;
    ctx->OMSetBlendState(pass.blendNone, nullptr, 0xffffffff);
    ctx->VSSetShader(pass.vsFs, nullptr, 0);
    ID3D11SamplerState* samplers[1] = {pass.sampler};
    ctx->PSSetSamplers(0, 1, samplers);

    // Y pass: switch RT before binding SRV (RGBA RT was still RTV via begin();
    // D3D11 rejects the SRV of a resource still bound as RTV).
    ID3D11RenderTargetView* rtvs[1] = {rtvY};
    ctx->OMSetRenderTargets(1, rtvs, nullptr);
    ID3D11ShaderResourceView* srvs[1] = {rtSrv};
    ctx->PSSetShaderResources(0, 1, srvs);
    SetViewport(ctx, static_cast<float>(width), static_cast<float>(height));
    ctx->PSSetShader(pass.psY, nullptr, 0);
    ctx->Draw(3, 0);

    // UV pass at half resolution.
    rtvs[0] = rtvUv;
    ctx->OMSetRenderTargets(1, rtvs, nullptr);
    SetViewport(ctx, static_cast<float>(width / 2), static_cast<float>(height / 2));
    ctx->PSSetShader(pass.psUv, nullptr, 0);
    ctx->Draw(3, 0);

    ID3D11ShaderResourceView* none[1] = {nullptr};
    ctx->PSSetShaderResources(0, 1, none);
}

void EnsureResizeTarget(ComposePass& pass, OutputState& state, uint32_t w, uint32_t h) {
    if (state.resize.rgbaTex && state.resize.w == w && state.resize.h == h) return;
    D3D11_TEXTURE2D_DESC rd = {};
    rd.Width = w;
    rd.Height = h;
    rd.MipLevels = 1;
    rd.ArraySize = 1;
    rd.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    rd.SampleDesc.Count = 1;
    rd.SampleDesc.Quality = 0;
    rd.Usage = D3D11_USAGE_DEFAULT;
    rd.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
    rd.CPUAccessFlags = 0;
    rd.MiscFlags = 0;
    ResizeTarget out;
    CheckHr(pass.device->CreateTexture2D(&rd, nullptr, out.rgbaTex.GetAddressOf()),
            "CreateTexture2D resize rgba");
    CheckHr(pass.device->CreateRenderTargetView(out.rgbaTex.Get(), nullptr,
                                                out.rgbaRtv.GetAddressOf()),
            "CreateRenderTargetView resize rgba");
    CheckHr(pass.device->CreateShaderResourceView(out.rgbaTex.Get(), nullptr,
                                                  out.rgbaSrv.GetAddressOf()),
            "CreateShaderResourceView resize rgba");

    D3D11_TEXTURE2D_DESC nvd = rd;
    nvd.Format = DXGI_FORMAT_NV12;
    CheckHr(pass.device->CreateTexture2D(&nvd, nullptr, out.nv12.GetAddressOf()),
            "CreateTexture2D resize nv12");
    const D3D11_RENDER_TARGET_VIEW_DESC yDesc = Nv12RtvDesc(DXGI_FORMAT_R8_UNORM);
    const D3D11_RENDER_TARGET_VIEW_DESC uvDesc = Nv12RtvDesc(DXGI_FORMAT_R8G8_UNORM);
    CheckHr(pass.device->CreateRenderTargetView(out.nv12.Get(), &yDesc,
                                                out.nv12RtvY.GetAddressOf()),
            "CreateRenderTargetView resize Y");
    CheckHr(pass.device->CreateRenderTargetView(out.nv12.Get(), &uvDesc,
                                                out.nv12RtvUv.GetAddressOf()),
            "CreateRenderTargetView resize UV");
    out.w = w;
    out.h = h;
    state.resize = std::move(out);
}

void BlitResized(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                 uint32_t targetW, uint32_t targetH) {
    EnsureResizeTarget(pass, state, targetW, targetH);
    ID3D11DeviceContext* ctx = pass.ctx;
    ctx->OMSetBlendState(pass.blendNone, nullptr, 0xffffffff);
    ID3D11RenderTargetView* rtvs[1] = {state.resize.rgbaRtv.Get()};
    ctx->OMSetRenderTargets(1, rtvs, nullptr);
    ID3D11ShaderResourceView* srvs[1] = {rtSrv};
    ctx->PSSetShaderResources(0, 1, srvs);
    ctx->VSSetShader(pass.vsFs, nullptr, 0);
    ctx->PSSetShader(pass.psTex, nullptr, 0);
    ID3D11SamplerState* samplers[1] = {pass.sampler};
    ctx->PSSetSamplers(0, 1, samplers);
    SetViewport(ctx, static_cast<float>(targetW), static_cast<float>(targetH));
    ctx->Draw(3, 0);
    ID3D11ShaderResourceView* none[1] = {nullptr};
    ctx->PSSetShaderResources(0, 1, none);
}

Readback ReadbackResized(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                         uint32_t targetW, uint32_t targetH) {
    const uint32_t w = (std::max(targetW, 1u) + 1u) & ~1u;
    const uint32_t h = (std::max(targetH, 1u) + 1u) & ~1u;
    const uint32_t outW = std::max(targetW, 1u);
    const uint32_t outH = std::max(targetH, 1u);

    BlitResized(pass, state, rtSrv, w, h);
    EnsureStaging(pass, state.liveStaging, w, h, DXGI_FORMAT_R8G8B8A8_UNORM);
    pass.ctx->CopyResource(state.liveStaging.tex.Get(), state.resize.rgbaTex.Get());
    D3D11_MAPPED_SUBRESOURCE m = {};
    CheckHr(pass.ctx->Map(state.liveStaging.tex.Get(), 0, D3D11_MAP_READ, 0, &m),
            "Map live readback staging");
    Readback out;
    out.width = outW;
    out.height = outH;
    out.pixels.resize(static_cast<size_t>(outW) * outH * 4);
    const size_t rowBytes = static_cast<size_t>(outW) * 4;
    for (uint32_t y = 0; y < outH; ++y) {
        const uint8_t* srcRow =
            static_cast<const uint8_t*>(m.pData) + static_cast<size_t>(y) * m.RowPitch;
        std::memcpy(out.pixels.data() + static_cast<size_t>(y) * rowBytes, srcRow, rowBytes);
    }
    pass.ctx->Unmap(state.liveStaging.tex.Get(), 0);
    return out;
}

Readback ReadbackDirect(ComposePass& pass, ID3D11Texture2D* rtTex, ID3D11Texture2D* stagingTex,
                        uint32_t renderW, uint32_t renderH) {
    pass.ctx->CopyResource(stagingTex, rtTex);
    D3D11_MAPPED_SUBRESOURCE m = {};
    CheckHr(pass.ctx->Map(stagingTex, 0, D3D11_MAP_READ, 0, &m), "Map direct staging");
    Readback out;
    out.width = renderW;
    out.height = renderH;
    out.pixels.resize(static_cast<size_t>(renderW) * renderH * 4);
    const size_t row = static_cast<size_t>(renderW) * 4;
    for (uint32_t y = 0; y < renderH; ++y) {
        const uint8_t* src =
            static_cast<const uint8_t*>(m.pData) + static_cast<size_t>(y) * m.RowPitch;
        std::memcpy(out.pixels.data() + static_cast<size_t>(y) * row, src, row);
    }
    pass.ctx->Unmap(stagingTex, 0);
    return out;
}

ID3D11Texture2D* Nv12Source(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                            ID3D11RenderTargetView* mainRtvY,
                            ID3D11RenderTargetView* mainRtvUv, ID3D11Texture2D* mainNv12,
                            uint32_t renderW, uint32_t renderH, uint32_t targetW,
                            uint32_t targetH) {
    if (targetW == renderW && targetH == renderH) {
        RenderNv12(pass, mainRtvY, mainRtvUv, rtSrv, renderW, renderH);
        return mainNv12;
    }
    // Same sequence as rgb_to_nv12_scaled, "produce" half.
    BlitResized(pass, state, rtSrv, targetW, targetH);
    ResizeTarget& t = state.resize;
    ID3D11RenderTargetView* rtvs[1] = {t.nv12RtvY.Get()};
    pass.ctx->OMSetRenderTargets(1, rtvs, nullptr);
    ID3D11ShaderResourceView* srvs[1] = {t.rgbaSrv.Get()};
    pass.ctx->PSSetShaderResources(0, 1, srvs);
    SetViewport(pass.ctx, static_cast<float>(targetW), static_cast<float>(targetH));
    pass.ctx->PSSetShader(pass.psY, nullptr, 0);
    pass.ctx->Draw(3, 0);

    rtvs[0] = t.nv12RtvUv.Get();
    pass.ctx->OMSetRenderTargets(1, rtvs, nullptr);
    SetViewport(pass.ctx, static_cast<float>(targetW / 2), static_cast<float>(targetH / 2));
    pass.ctx->PSSetShader(pass.psUv, nullptr, 0);
    pass.ctx->Draw(3, 0);
    ID3D11ShaderResourceView* none[1] = {nullptr};
    pass.ctx->PSSetShaderResources(0, 1, none);
    return t.nv12.Get();
}

void RgbToNv12Scaled(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                     ID3D11RenderTargetView* mainRtvY, ID3D11RenderTargetView* mainRtvUv,
                     ID3D11Texture2D* mainNv12, uint32_t renderW, uint32_t renderH,
                     uint32_t targetW, uint32_t targetH, ID3D11Texture2D* dstTex, uint32_t slice) {
    ID3D11Texture2D* srcTex = Nv12Source(pass, state, rtSrv, mainRtvY, mainRtvUv, mainNv12,
                                         renderW, renderH, targetW, targetH);
    pass.ctx->CopySubresourceRegion(dstTex, slice, 0, 0, 0, srcTex, 0, nullptr);
}

void ReadNv12Scaled(ComposePass& pass, OutputState& state, ID3D11ShaderResourceView* rtSrv,
                    ID3D11RenderTargetView* mainRtvY, ID3D11RenderTargetView* mainRtvUv,
                    ID3D11Texture2D* mainNv12, uint32_t renderW, uint32_t renderH,
                    uint32_t targetW, uint32_t targetH, uint8_t* dstY, size_t pitchY,
                    uint8_t* dstUV, size_t pitchUV) {
    ID3D11Texture2D* srcTex = Nv12Source(pass, state, rtSrv, mainRtvY, mainRtvUv, mainNv12,
                                         renderW, renderH, targetW, targetH);
    EnsureStaging(pass, state.nv12Staging, targetW, targetH, DXGI_FORMAT_NV12);
    ID3D11Texture2D* staging = state.nv12Staging.tex.Get();
    pass.ctx->CopyResource(staging, srcTex);
    D3D11_MAPPED_SUBRESOURCE m = {};
    CheckHr(pass.ctx->Map(staging, 0, D3D11_MAP_READ, 0, &m), "Map NV12 staging");
    // Mapped NV12 layout: Y on targetH rows of RowPitch then UV on targetH/2 rows
    // at the same pitch. Copy row by row; both pitches may differ.
    const size_t row = std::min({static_cast<size_t>(targetW), static_cast<size_t>(m.RowPitch),
                                 pitchY});
    for (uint32_t y = 0; y < targetH; ++y) {
        const uint8_t* s = static_cast<const uint8_t*>(m.pData) +
                           static_cast<size_t>(y) * m.RowPitch;
        std::memcpy(dstY + static_cast<size_t>(y) * pitchY, s, row);
    }
    const uint8_t* uvSrc = static_cast<const uint8_t*>(m.pData) +
                           static_cast<size_t>(m.RowPitch) * targetH;
    const size_t uvRow = std::min({static_cast<size_t>(targetW),
                                   static_cast<size_t>(m.RowPitch), pitchUV});
    for (uint32_t y = 0; y < targetH / 2; ++y) {
        const uint8_t* s = uvSrc + static_cast<size_t>(y) * m.RowPitch;
        std::memcpy(dstUV + static_cast<size_t>(y) * pitchUV, s, uvRow);
    }
    pass.ctx->Unmap(staging, 0);
}

void ComposeFrameMb(ComposePass& pass, uint32_t n, uint32_t renderW, uint32_t renderH,
                    ID3D11Texture2D* rtTex, ID3D11ShaderResourceView* rtSrv,
                    ID3D11RenderTargetView* accumRtv, ID3D11Texture2D* accumTex,
                    const std::function<void(float)>& composeAt, uint32_t frame) {
    if (n <= 1) {
        composeAt(static_cast<float>(frame));
        return;
    }
    ID3D11DeviceContext* ctx = pass.ctx;
    const float zero[4] = {0.0f, 0.0f, 0.0f, 0.0f};
    ctx->ClearRenderTargetView(accumRtv, zero);
    const float w = 1.0f / static_cast<float>(n);
    for (uint32_t k = 0; k < n; ++k) {
        const float tf = static_cast<float>(frame) +
                         (static_cast<float>(k) + 0.5f) / static_cast<float>(n) - 0.5f;
        composeAt(tf);
        // accum += rt * (1/n) (blend factor = 1/n, dest = ONE).
        ID3D11RenderTargetView* rtvs[1] = {accumRtv};
        ctx->OMSetRenderTargets(1, rtvs, nullptr);
        ID3D11ShaderResourceView* srvs[1] = {rtSrv};
        ctx->PSSetShaderResources(0, 1, srvs);
        ctx->VSSetShader(pass.vsFs, nullptr, 0);
        ctx->PSSetShader(pass.psTex, nullptr, 0);
        ID3D11SamplerState* samplers[1] = {pass.sampler};
        ctx->PSSetSamplers(0, 1, samplers);
        SetViewport(ctx, static_cast<float>(renderW), static_cast<float>(renderH));
        const float factor[4] = {w, w, w, w};
        ctx->OMSetBlendState(pass.blendAdd, factor, 0xffffffff);
        UploadCb(pass, LayerCB{});
        ctx->Draw(3, 0);
        ID3D11ShaderResourceView* none[1] = {nullptr};
        ctx->PSSetShaderResources(0, 1, none);
    }
    // Copy the accumulator into the RT (rgb_to_nv12 samples rt_srv).
    ctx->CopyResource(rtTex, accumTex);
}

} // namespace windowrec
