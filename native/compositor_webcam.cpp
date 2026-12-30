#include "compositor_webcam.h"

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

void CaptureWebcamRgb(ComposePass& pass, SegCapture& cache, ID3D11ShaderResourceView* wy,
                      ID3D11ShaderResourceView* wuv, const float src[4], uint32_t width,
                      uint32_t height, std::vector<uint8_t>& out) {
    if (width == 0 || height == 0) {
        throw std::runtime_error("webcam capture has zero dimensions (" +
                                 std::to_string(width) + "x" + std::to_string(height) + ")");
    }
    if (!cache.rtv || cache.width != width || cache.height != height) {
        D3D11_TEXTURE2D_DESC td = {};
        td.Width = width;
        td.Height = height;
        td.MipLevels = 1;
        td.ArraySize = 1;
        td.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
        td.SampleDesc.Count = 1;
        td.SampleDesc.Quality = 0;
        td.Usage = D3D11_USAGE_DEFAULT;
        td.BindFlags = D3D11_BIND_RENDER_TARGET;
        td.CPUAccessFlags = 0;
        td.MiscFlags = 0;
        Microsoft::WRL::ComPtr<ID3D11Texture2D> rt;
        CheckHr(pass.device->CreateTexture2D(&td, nullptr, rt.GetAddressOf()),
                "CreateTexture2D seg capture");
        Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rtv;
        CheckHr(pass.device->CreateRenderTargetView(rt.Get(), nullptr, rtv.GetAddressOf()),
                "CreateRenderTargetView seg capture");
        D3D11_TEXTURE2D_DESC sd = td;
        sd.Usage = D3D11_USAGE_STAGING;
        sd.BindFlags = 0;
        sd.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        Microsoft::WRL::ComPtr<ID3D11Texture2D> staging;
        CheckHr(pass.device->CreateTexture2D(&sd, nullptr, staging.GetAddressOf()),
                "CreateTexture2D seg staging");
        cache.rt = rt;
        cache.rtv = rtv;
        cache.staging = staging;
        cache.width = width;
        cache.height = height;
    }

    BindMainState(pass);
    pass.ctx->OMSetBlendState(pass.blendNone, nullptr, 0xffffffff);
    ID3D11RenderTargetView* rtvs[1] = {cache.rtv.Get()};
    pass.ctx->OMSetRenderTargets(1, rtvs, nullptr);
    D3D11_VIEWPORT vp = {};
    vp.TopLeftX = 0.0f;
    vp.TopLeftY = 0.0f;
    vp.Width = static_cast<float>(width);
    vp.Height = static_cast<float>(height);
    vp.MinDepth = 0.0f;
    vp.MaxDepth = 1.0f;
    pass.ctx->RSSetViewports(1, &vp);

    // Full target frame, no corners/motion blur: the model wants the image, not
    // the presentation styling.
    LayerCB cb = {};
    const float full[4] = {0.0f, 0.0f, 1.0f, 1.0f};
    std::memcpy(cb.dst, full, sizeof(cb.dst));
    std::memcpy(cb.src, src, sizeof(cb.src));
    cb.quadPx[0] = static_cast<float>(width);
    cb.quadPx[1] = static_cast<float>(height);
    cb.mode = 0.0f;
    cb.color[0] = 0.0f;
    cb.color[1] = 0.0f;
    cb.color[2] = 0.0f;
    cb.color[3] = 1.0f;
    cb.mb[0] = 1.0f;
    cb.mb[1] = 1.0f;
    cb.mb[2] = 1.0f;
    cb.mb[3] = 0.0f;
    DrawVideo(pass, cb, wy, wuv);

    pass.ctx->CopyResource(cache.staging.Get(), cache.rt.Get());
    D3D11_MAPPED_SUBRESOURCE mapped = {};
    CheckHr(pass.ctx->Map(cache.staging.Get(), 0, D3D11_MAP_READ, 0, &mapped),
            "Map seg staging");
    out.clear();
    out.reserve(static_cast<size_t>(width) * height * 3);
    for (uint32_t row = 0; row < height; ++row) {
        const auto* line =
            static_cast<const uint8_t*>(mapped.pData) + static_cast<size_t>(row) * mapped.RowPitch;
        for (uint32_t col = 0; col < width; ++col) {
            const uint8_t* px = line + static_cast<size_t>(col) * 4;
            out.push_back(px[0]);
            out.push_back(px[1]);
            out.push_back(px[2]);
        }
    }
    pass.ctx->Unmap(cache.staging.Get(), 0);
}

void SetWebcamMask(ID3D11Device* device, ID3D11DeviceContext* ctx, WebcamMask& mask,
                   const uint8_t* data, size_t size, uint32_t width, uint32_t height) {
    if (width == 0 || height == 0) {
        throw std::runtime_error("webcam mask has zero dimensions (" + std::to_string(width) +
                                 "x" + std::to_string(height) + ")");
    }
    const size_t expected = static_cast<size_t>(width) * height;
    if (!data || size < expected) {
        throw std::runtime_error("webcam mask too short: " + std::to_string(size) + " bytes for " +
                                 std::to_string(width) + "x" + std::to_string(height));
    }
    if (!mask.tex || mask.width != width || mask.height != height) {
        D3D11_TEXTURE2D_DESC td = {};
        td.Width = width;
        td.Height = height;
        td.MipLevels = 1;
        td.ArraySize = 1;
        td.Format = DXGI_FORMAT_R8_UNORM;
        td.SampleDesc.Count = 1;
        td.SampleDesc.Quality = 0;
        td.Usage = D3D11_USAGE_DYNAMIC;
        td.BindFlags = D3D11_BIND_SHADER_RESOURCE;
        td.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
        td.MiscFlags = 0;
        Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
        CheckHr(device->CreateTexture2D(&td, nullptr, tex.GetAddressOf()),
                "CreateTexture2D webcam mask");
        Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
        CheckHr(device->CreateShaderResourceView(tex.Get(), nullptr, srv.GetAddressOf()),
                "CreateShaderResourceView webcam mask");
        mask.tex = tex;
        mask.srv = srv;
        mask.width = width;
        mask.height = height;
    }
    D3D11_MAPPED_SUBRESOURCE mapped = {};
    CheckHr(ctx->Map(mask.tex.Get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped), "Map webcam mask");
    // RowPitch is driver-aligned: copy row by row, not one block.
    for (uint32_t row = 0; row < height; ++row) {
        uint8_t* dst =
            static_cast<uint8_t*>(mapped.pData) + static_cast<size_t>(row) * mapped.RowPitch;
        std::memcpy(dst, data + static_cast<size_t>(row) * width, width);
    }
    ctx->Unmap(mask.tex.Get(), 0);
}

} // namespace windowrec
