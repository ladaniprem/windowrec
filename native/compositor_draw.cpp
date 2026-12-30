#include "compositor_draw.h"

#include <algorithm>
#include <cstring>
#include <stdexcept>
#include <string>

namespace windowrec {
namespace {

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

} // namespace

bool BackgroundBlurSteps(float amount, int* levels, float* offset) {
    constexpr float kRadiusAtFull = 2.0f * 8.0f * 2.2f;
    if (!(amount > 0.001f)) return false;
    const float radius = std::min(amount, 1.0f) * kRadiusAtFull;
    const int levelCount = radius <= 4.0f ? 1 : (radius <= 12.0f ? 2 : 3);
    if (levels) *levels = levelCount;
    if (offset) *offset = radius / static_cast<float>(1 << levelCount);
    return true;
}

void UploadCb(ComposePass& pass, const LayerCB& cb) {
    D3D11_MAPPED_SUBRESOURCE mapped = {};
    if (FAILED(pass.ctx->Map(pass.layerCb, 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped))) {
        throw std::runtime_error("upload_cb: Map failed");
    }
    std::memcpy(mapped.pData, &cb, sizeof(cb));
    pass.ctx->Unmap(pass.layerCb, 0);
    ID3D11Buffer* cbufs[1] = {pass.layerCb};
    pass.ctx->VSSetConstantBuffers(0, 1, cbufs);
    pass.ctx->PSSetConstantBuffers(0, 1, cbufs);
}

void FsPass(ComposePass& pass, ID3D11RenderTargetView* rtv, ID3D11ShaderResourceView* srv,
            ID3D11PixelShader* ps, uint32_t w, uint32_t h, const float fx[4]) {
    ID3D11DeviceContext* ctx = pass.ctx;
    ctx->OMSetBlendState(pass.blendNone, nullptr, 0xffffffff);
    ID3D11RenderTargetView* rtvs[1] = {rtv};
    ctx->OMSetRenderTargets(1, rtvs, nullptr);
    ID3D11ShaderResourceView* srvs[1] = {srv};
    ctx->PSSetShaderResources(0, 1, srvs);
    ctx->VSSetShader(pass.vsFs, nullptr, 0);
    ctx->PSSetShader(ps, nullptr, 0);
    ID3D11SamplerState* samplers[1] = {pass.sampler};
    ctx->PSSetSamplers(0, 1, samplers);
    SetViewport(ctx, static_cast<float>(w), static_cast<float>(h));
    LayerCB cb = {};
    std::memcpy(cb.fx, fx, sizeof(cb.fx));
    UploadCb(pass, cb);
    ctx->Draw(3, 0);
    ID3D11ShaderResourceView* none[1] = {nullptr};
    ctx->PSSetShaderResources(0, 1, none);
}

void DrawLayer(ComposePass& pass, const LayerCB& cb) {
    UploadCb(pass, cb);
    pass.ctx->PSSetShader(cb.NeedsModels() ? pass.psModels : pass.psMain, nullptr, 0);
    pass.ctx->Draw(4, 0);
}

void DrawVideo(ComposePass& pass, const LayerCB& cb, ID3D11ShaderResourceView* srvY,
               ID3D11ShaderResourceView* srvUv) {
    ID3D11ShaderResourceView* srvs[2] = {srvY, srvUv};
    pass.ctx->PSSetShaderResources(0, 2, srvs);
    const bool full = pass.srvCache && pass.srvCache->IsFullRange(srvY);
    ID3D11Buffer* range[1] = {pass.rangeCb[full ? 1 : 0]};
    pass.ctx->PSSetConstantBuffers(1, 1, range);
    DrawLayer(pass, cb);
}

void DrawSolid(ComposePass& pass, const LayerCB& cb) {
    DrawLayer(pass, cb);
}

void BlurBg(ComposePass& pass, uint32_t renderW, uint32_t renderH, float amount,
            ID3D11RenderTargetView* rtRtv, ID3D11ShaderResourceView* rtSrv,
            ID3D11RenderTargetView* halfRtv, ID3D11ShaderResourceView* halfSrv,
            ID3D11RenderTargetView* qRtv, ID3D11ShaderResourceView* qSrv,
            ID3D11RenderTargetView* eRtv, ID3D11ShaderResourceView* eSrv) {
    int levels = 0;
    float offset = 0.0f;
    if (!BackgroundBlurSteps(amount, &levels, &offset)) return;

    struct Level {
        ID3D11RenderTargetView* rtv;
        ID3D11ShaderResourceView* srv;
        uint32_t w;
        uint32_t h;
    };
    const uint32_t halfW = renderW / 2;
    const uint32_t halfH = renderH / 2;
    const Level pyramid[4] = {
        {rtRtv, rtSrv, renderW, renderH},
        {halfRtv, halfSrv, halfW, halfH},
        {qRtv, qSrv, halfW / 2, halfH / 2},
        {eRtv, eSrv, halfW / 4, halfH / 4},
    };
    auto fxFor = [&](uint32_t sw, uint32_t sh) {
        return std::array<float, 4>{1.0f / static_cast<float>(std::max(sw, 1u)),
                                    1.0f / static_cast<float>(std::max(sh, 1u)), offset, 0.0f};
    };
    for (int i = 0; i < levels; ++i) {
        const Level& src = pyramid[i];
        const Level& dst = pyramid[i + 1];
        const auto fx = fxFor(src.w, src.h);
        FsPass(pass, dst.rtv, src.srv, pass.psKawaseDown, dst.w, dst.h, fx.data());
    }
    for (int i = levels - 1; i >= 0; --i) {
        const Level& src = pyramid[i + 1];
        const Level& dst = pyramid[i];
        const auto fx = fxFor(src.w, src.h);
        FsPass(pass, dst.rtv, src.srv, pass.psKawaseUp, dst.w, dst.h, fx.data());
    }
}

} // namespace windowrec
