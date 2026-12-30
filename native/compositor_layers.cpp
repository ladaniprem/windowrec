#include "compositor_layers.h"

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

void BindMainState(ComposePass& pass) {
    BindComposeState(pass.ctx, pass.mainRtv, static_cast<float>(pass.renderW),
                     static_cast<float>(pass.renderH), pass.vsMain, pass.psMain, pass.sampler,
                     pass.blend);
}

} // namespace

void EnsureTextLayer(ID3D11Device* device, uint32_t width, uint32_t height, TextLayer& cache) {
    if (cache.tex && cache.width == width && cache.height == height) return;
    D3D11_TEXTURE2D_DESC d = {};
    d.Width = width;
    d.Height = height;
    d.MipLevels = 1;
    d.ArraySize = 1;
    d.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    d.SampleDesc.Count = 1;
    d.SampleDesc.Quality = 0;
    d.Usage = D3D11_USAGE_DEFAULT;
    d.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
    d.CPUAccessFlags = 0;
    d.MiscFlags = 0;
    TextLayer layer;
    CheckHr(device->CreateTexture2D(&d, nullptr, layer.tex.GetAddressOf()),
            "CreateTexture2D (text layer)");
    CheckHr(device->CreateRenderTargetView(layer.tex.Get(), nullptr, layer.rtv.GetAddressOf()),
            "CreateRenderTargetView (text layer)");
    CheckHr(device->CreateShaderResourceView(layer.tex.Get(), nullptr, layer.srv.GetAddressOf()),
            "CreateShaderResourceView (text layer)");
    layer.width = width;
    layer.height = height;
    cache = std::move(layer);
}

void ImageCoverUv(float imageWidth, float imageHeight, float outputAspect, float uv[4]) {
    const float ai = imageWidth / imageHeight;
    const float ao = outputAspect;
    if (ai > ao) {
        // Crop horizontally.
        const float vis = ao / ai;
        uv[0] = (1.0f - vis) * 0.5f;
        uv[1] = 0.0f;
        uv[2] = 1.0f - (1.0f - vis) * 0.5f;
        uv[3] = 1.0f;
    } else {
        // Crop vertically.
        const float vis = ai / ao;
        uv[0] = 0.0f;
        uv[1] = (1.0f - vis) * 0.5f;
        uv[2] = 1.0f;
        uv[3] = 1.0f - (1.0f - vis) * 0.5f;
    }
}

void DrawImageIn(ComposePass& pass, ID3D11ShaderResourceView* srv, uint32_t imageW,
                 uint32_t imageH, const float dst[4], const float quadPx[2], float radiusPx,
                 float outputAspect, const float anim[2], const float mb[4]) {
    float uv[4];
    ImageCoverUv(static_cast<float>(imageW), static_cast<float>(imageH), outputAspect, uv);
    ID3D11ShaderResourceView* srvs[1] = {srv};
    pass.ctx->PSSetShaderResources(2, 1, srvs);
    LayerCB cb = {};
    std::memcpy(cb.dst, dst, sizeof(cb.dst));
    std::memcpy(cb.src, uv, sizeof(cb.src));
    cb.quadPx[0] = quadPx[0];
    cb.quadPx[1] = quadPx[1];
    cb.radiusPx = radiusPx;
    cb.mode = 6.0f;
    cb.fx[0] = 0.0f;
    cb.fx[1] = 0.0f;
    cb.fx[2] = anim[0];
    cb.fx[3] = anim[1];
    std::memcpy(cb.mb, mb, sizeof(cb.mb));
    DrawLayer(pass, cb);
}

void DrawImageBg(ComposePass& pass, ID3D11ShaderResourceView* srv, uint32_t imageW,
                 uint32_t imageH, float outputAspect, const float anim[2], const float mb[4]) {
    const float full[4] = {0.0f, 0.0f, 1.0f, 1.0f};
    const float noQuad[2] = {0.0f, 0.0f};
    DrawImageIn(pass, srv, imageW, imageH, full, noQuad, 0.0f, outputAspect, anim, mb);
}

bool ApplyShaderEffect(ComposePass& pass, ID3D11Texture2D* dstTex, ID3D11RenderTargetView* dstRtv,
                       ID3D11VertexShader* vs, ID3D11PixelShader* ps, FxContext cb,
                       const void* paramsBytes, size_t paramsByteCount, ID3D11Buffer* fxContextCb,
                       ID3D11Buffer* fxParamsCb, ID3D11Texture2D* annCopy,
                       ID3D11ShaderResourceView* annCopySrv,
                       ID3D11ShaderResourceView* footageSrv, ID3D11ShaderResourceView* imageSrv,
                       uint32_t imageW, uint32_t imageH) {
    if (imageSrv && imageW > 0 && imageH > 0) {
        const float w = static_cast<float>(imageW);
        const float h = static_cast<float>(imageH);
        cb.image[0] = w;
        cb.image[1] = h;
        cb.image[2] = w / std::max(h, 1.0f);
        cb.image[3] = 1.0f;
    }
    ID3D11DeviceContext* ctx = pass.ctx;
    if (!UploadBytes(ctx, fxContextCb, &cb, sizeof(cb))) return false;
    const size_t paramsSize = std::min(paramsByteCount, kFxParamsBufferBytes);
    if (paramsSize > 0 && !UploadBytes(ctx, fxParamsCb, paramsBytes, paramsSize)) return false;

    // Never read the target being drawn: copy it into ann_copy first.
    ctx->CopySubresourceRegion(annCopy, 0, 0, 0, 0, dstTex, 0, nullptr);
    ID3D11RenderTargetView* rtvs[1] = {dstRtv};
    ctx->OMSetRenderTargets(1, rtvs, nullptr);
    D3D11_VIEWPORT vp = {};
    vp.TopLeftX = 0.0f;
    vp.TopLeftY = 0.0f;
    vp.Width = static_cast<float>(pass.renderW);
    vp.Height = static_cast<float>(pass.renderH);
    vp.MinDepth = 0.0f;
    vp.MaxDepth = 1.0f;
    ctx->RSSetViewports(1, &vp);
    ctx->IASetPrimitiveTopology(D3D_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
    ctx->VSSetShader(vs, nullptr, 0);
    ctx->PSSetShader(ps, nullptr, 0);
    ID3D11ShaderResourceView* srv0[1] = {annCopySrv};
    ctx->PSSetShaderResources(0, 1, srv0);
    ID3D11ShaderResourceView* srv45[2] = {footageSrv, imageSrv};
    ctx->PSSetShaderResources(4, 2, srv45);
    ID3D11SamplerState* samplers[1] = {pass.sampler};
    ctx->PSSetSamplers(1, 1, samplers);
    ID3D11Buffer* fxBufs[2] = {fxContextCb, fxParamsCb};
    ctx->PSSetConstantBuffers(2, 2, fxBufs);
    ctx->OMSetBlendState(pass.blendNone, nullptr, 0xffffffff);
    ctx->Draw(3, 0);
    ID3D11ShaderResourceView* noneSrv[2] = {nullptr, nullptr};
    ctx->PSSetShaderResources(0, 1, noneSrv);
    ctx->PSSetShaderResources(4, 2, noneSrv);
    ID3D11Buffer* noneCb[2] = {nullptr, nullptr};
    ctx->PSSetConstantBuffers(2, 2, noneCb);
    BindMainState(pass);
    return true;
}

} // namespace windowrec
