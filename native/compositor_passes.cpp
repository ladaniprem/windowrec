#include "compositor_passes.h"

#include <algorithm>
#include <cmath>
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

void SetViewport(ID3D11DeviceContext* ctx, uint32_t w, uint32_t h) {
    D3D11_VIEWPORT vp = {};
    vp.TopLeftX = 0.0f;
    vp.TopLeftY = 0.0f;
    vp.Width = static_cast<float>(w);
    vp.Height = static_cast<float>(h);
    vp.MinDepth = 0.0f;
    vp.MaxDepth = 1.0f;
    ctx->RSSetViewports(1, &vp);
}

// Creates an RGBA8 render-target + SRV with an exact mip count and GENERATE_MIPS.
RgbaTarget MakeMipTarget(ID3D11Device* device, uint32_t w, uint32_t h, uint32_t mipLevels) {
    D3D11_TEXTURE2D_DESC desc = {};
    desc.Width = w;
    desc.Height = h;
    desc.MipLevels = mipLevels;
    desc.ArraySize = 1;
    desc.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    desc.SampleDesc.Count = 1;
    desc.SampleDesc.Quality = 0;
    desc.Usage = D3D11_USAGE_DEFAULT;
    desc.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
    desc.CPUAccessFlags = 0;
    desc.MiscFlags = D3D11_RESOURCE_MISC_GENERATE_MIPS;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    CheckHr(device->CreateTexture2D(&desc, nullptr, tex.GetAddressOf()), "CreateTexture2D DOF");
    RgbaTarget target;
    CheckHr(device->CreateRenderTargetView(tex.Get(), nullptr, target.rtv.GetAddressOf()),
            "CreateRenderTargetView DOF");
    CheckHr(device->CreateShaderResourceView(tex.Get(), nullptr, target.srv.GetAddressOf()),
            "CreateShaderResourceView DOF");
    target.width = w;
    target.height = h;
    return target;
}

LayerCB ModeZeroCb(const float dst[4], const float src[4], uint32_t w, uint32_t h) {
    LayerCB cb = {};
    std::memcpy(cb.dst, dst, sizeof(cb.dst));
    std::memcpy(cb.src, src, sizeof(cb.src));
    cb.quadPx[0] = static_cast<float>(w);
    cb.quadPx[1] = static_cast<float>(h);
    cb.mode = 0.0f;
    cb.color[0] = 1.0f;
    cb.color[1] = 1.0f;
    cb.color[2] = 1.0f;
    cb.color[3] = 1.0f;
    std::memcpy(cb.srcPrev, src, sizeof(cb.srcPrev));
    std::memcpy(cb.dstPrev, dst, sizeof(cb.dstPrev));
    cb.mb[0] = 1.0f;
    cb.mb[1] = 0.0f;
    cb.mb[2] = 1.0f;
    cb.mb[3] = 0.0f;
    return cb;
}

} // namespace

int DofPyramidLevels(uint32_t w, uint32_t h) {
    uint32_t m = std::max(std::max(w, h), 1u);
    int bits = 0;
    while (m > 0) {
        ++bits;
        m >>= 1;
    }
    return std::min(5, bits);
}

std::pair<uint32_t, uint32_t> FootageCopyPx(const float contentCut[4], float texW, float texH) {
    auto side = [](float a, float b, float px) {
        const double value = std::round(std::fabs(b - a) * static_cast<double>(px));
        if (!(value > 1.0)) return 1u;
        if (value > 4096.0) return 4096u;
        return static_cast<uint32_t>(value);
    };
    return {side(contentCut[0], contentCut[2], texW),
            side(contentCut[1], contentCut[3], texH)};
}

ID3D11ShaderResourceView* FillDofPyramid(ComposePass& pass, RgbaTarget& cache,
                                         ID3D11ShaderResourceView* sy,
                                         ID3D11ShaderResourceView* suv, uint32_t texW,
                                         uint32_t texH) {
    const uint32_t w = std::max((texW + 1) / 2, 1u);
    const uint32_t h = std::max((texH + 1) / 2, 1u);
    if (!cache.rtv || cache.width != w || cache.height != h) {
        cache = MakeMipTarget(pass.device, w, h,
                              static_cast<uint32_t>(DofPyramidLevels(w, h)));
    }
    BindMainState(pass);
    // Unbind t5: the pyramid may still be bound from a previous tilted layer,
    // and a resource bound for read and write is dropped by the runtime.
    ID3D11ShaderResourceView* none5[1] = {nullptr};
    pass.ctx->PSSetShaderResources(5, 1, none5);
    ID3D11RenderTargetView* rtvs[1] = {cache.rtv.Get()};
    pass.ctx->OMSetRenderTargets(1, rtvs, nullptr);
    const float zero[4] = {0.0f, 0.0f, 0.0f, 0.0f};
    pass.ctx->ClearRenderTargetView(cache.rtv.Get(), zero);
    SetViewport(pass.ctx, w, h);
    const float full[4] = {0.0f, 0.0f, 1.0f, 1.0f};
    const LayerCB cb = ModeZeroCb(full, full, w, h);
    DrawVideo(pass, cb, sy, suv);
    BindMainState(pass);
    pass.ctx->GenerateMips(cache.srv.Get());
    return cache.srv.Get();
}

ID3D11ShaderResourceView* FillFootageCopy(ComposePass& pass, RgbaTarget& cache,
                                          ID3D11ShaderResourceView* sy,
                                          ID3D11ShaderResourceView* suv, const float cut[4],
                                          uint32_t texW, uint32_t texH) {
    const auto px = FootageCopyPx(cut, static_cast<float>(texW), static_cast<float>(texH));
    const uint32_t w = px.first;
    const uint32_t h = px.second;
    if (!cache.rtv || cache.width != w || cache.height != h) {
        cache = MakeRgbaTarget(pass.device, w, h, false);
    }
    BindMainState(pass);
    // Unbind t4: the copy may still be bound from the previous frame's effect.
    ID3D11ShaderResourceView* none4[1] = {nullptr};
    pass.ctx->PSSetShaderResources(4, 1, none4);
    ID3D11RenderTargetView* rtvs[1] = {cache.rtv.Get()};
    pass.ctx->OMSetRenderTargets(1, rtvs, nullptr);
    const float zero[4] = {0.0f, 0.0f, 0.0f, 0.0f};
    pass.ctx->ClearRenderTargetView(cache.rtv.Get(), zero);
    SetViewport(pass.ctx, w, h);
    const float full[4] = {0.0f, 0.0f, 1.0f, 1.0f};
    const LayerCB cb = ModeZeroCb(full, cut, w, h);
    DrawVideo(pass, cb, sy, suv);
    BindMainState(pass);
    return cache.srv.Get();
}

} // namespace windowrec
