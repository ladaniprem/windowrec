#include "compositor_misc.h"

#include <fstream>
#include <stdexcept>
#include <string>

#include "compositor_output.h"

namespace windowrec {
namespace {

void CheckHr(HRESULT hr, const char* what) {
    if (FAILED(hr)) {
        throw std::runtime_error(std::string(what) + " (HRESULT " +
                                 std::to_string(static_cast<unsigned>(hr)) + ")");
    }
}

} // namespace

void BlitTo(ComposePass& pass, ID3D11RenderTargetView* rtv, ID3D11ShaderResourceView* rtSrv,
            float x, float y, float w, float h) {
    ID3D11DeviceContext* ctx = pass.ctx;
    ctx->OMSetBlendState(pass.blendNone, nullptr, 0xffffffff);
    ID3D11RenderTargetView* rtvs[1] = {rtv};
    ctx->OMSetRenderTargets(1, rtvs, nullptr);
    ID3D11ShaderResourceView* srvs[1] = {rtSrv};
    ctx->PSSetShaderResources(0, 1, srvs);
    ctx->VSSetShader(pass.vsFs, nullptr, 0);
    ctx->PSSetShader(pass.psTex, nullptr, 0);
    ID3D11SamplerState* samplers[1] = {pass.sampler};
    ctx->PSSetSamplers(0, 1, samplers);
    ctx->IASetPrimitiveTopology(D3D_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP);
    D3D11_VIEWPORT vp = {};
    vp.TopLeftX = x;
    vp.TopLeftY = y;
    vp.Width = w;
    vp.Height = h;
    vp.MinDepth = 0.0f;
    vp.MaxDepth = 1.0f;
    ctx->RSSetViewports(1, &vp);
    UploadCb(pass, LayerCB{});
    ctx->Draw(3, 0);
    ID3D11ShaderResourceView* none[1] = {nullptr};
    ctx->PSSetShaderResources(0, 1, none);
}

size_t DumpRaw(ComposePass& pass, ID3D11Texture2D* rtTex, ID3D11Texture2D* stagingTex,
               uint32_t renderW, uint32_t renderH, const std::string& path) {
    Readback data = ReadbackDirect(pass, rtTex, stagingTex, renderW, renderH);
    std::ofstream out(path, std::ios::binary);
    if (!out) throw std::runtime_error("cannot open " + path);
    out.write(reinterpret_cast<const char*>(data.pixels.data()),
              static_cast<std::streamsize>(data.pixels.size()));
    if (!out) throw std::runtime_error("write failed: " + path);
    return data.pixels.size();
}

size_t DumpNv12(ComposePass& pass, ID3D11Texture2D* nv12Tex, uint32_t renderW,
                uint32_t renderH, const std::string& path) {
    D3D11_TEXTURE2D_DESC sd = {};
    sd.Width = renderW;
    sd.Height = renderH;
    sd.MipLevels = 1;
    sd.ArraySize = 1;
    sd.Format = DXGI_FORMAT_NV12;
    sd.SampleDesc.Count = 1;
    sd.SampleDesc.Quality = 0;
    sd.Usage = D3D11_USAGE_STAGING;
    sd.BindFlags = 0;
    sd.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
    sd.MiscFlags = 0;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> stg;
    CheckHr(pass.device->CreateTexture2D(&sd, nullptr, stg.GetAddressOf()),
            "CreateTexture2D dump staging");
    pass.ctx->CopyResource(stg.Get(), nv12Tex);
    D3D11_MAPPED_SUBRESOURCE m = {};
    CheckHr(pass.ctx->Map(stg.Get(), 0, D3D11_MAP_READ, 0, &m), "Map dump staging");
    std::vector<uint8_t> out;
    out.reserve(static_cast<size_t>(renderW) * renderH * 3 / 2);
    for (uint32_t y = 0; y < renderH; ++y) {
        const uint8_t* row =
            static_cast<const uint8_t*>(m.pData) + static_cast<size_t>(y) * m.RowPitch;
        out.insert(out.end(), row, row + renderW);
    }
    const uint8_t* uvBase =
        static_cast<const uint8_t*>(m.pData) + static_cast<size_t>(m.RowPitch) * renderH;
    for (uint32_t y = 0; y < renderH / 2; ++y) {
        const uint8_t* row = uvBase + static_cast<size_t>(y) * m.RowPitch;
        out.insert(out.end(), row, row + renderW);
    }
    pass.ctx->Unmap(stg.Get(), 0);
    std::ofstream file(path, std::ios::binary);
    if (!file) throw std::runtime_error("cannot open " + path);
    file.write(reinterpret_cast<const char*>(out.data()), static_cast<std::streamsize>(out.size()));
    if (!file) throw std::runtime_error("write failed: " + path);
    return out.size();
}

} // namespace windowrec
