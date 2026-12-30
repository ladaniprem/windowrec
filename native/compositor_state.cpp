#include "compositor_state.h"

#include <cstring>
#include <limits>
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

Microsoft::WRL::ComPtr<ID3D11Buffer> MakeDynamicConstantBuffer(ID3D11Device* device,
                                                               uint32_t byteWidth,
                                                               const char* what) {
    D3D11_BUFFER_DESC desc = {};
    desc.ByteWidth = byteWidth;
    desc.Usage = D3D11_USAGE_DYNAMIC;
    desc.BindFlags = D3D11_BIND_CONSTANT_BUFFER;
    desc.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
    Microsoft::WRL::ComPtr<ID3D11Buffer> buffer;
    CheckHr(device->CreateBuffer(&desc, nullptr, buffer.GetAddressOf()), what);
    return buffer;
}

Microsoft::WRL::ComPtr<ID3D11Buffer> MakeRangeBuffer(ID3D11Device* device, float full) {
    const float data[4] = {full, 0.0f, 0.0f, 0.0f};
    D3D11_BUFFER_DESC desc = {};
    desc.ByteWidth = sizeof(data);
    desc.Usage = D3D11_USAGE_IMMUTABLE;
    desc.BindFlags = D3D11_BIND_CONSTANT_BUFFER;
    D3D11_SUBRESOURCE_DATA init = {};
    init.pSysMem = data;
    Microsoft::WRL::ComPtr<ID3D11Buffer> buffer;
    CheckHr(device->CreateBuffer(&desc, &init, buffer.GetAddressOf()), "CreateBuffer range");
    return buffer;
}

} // namespace

CoreStates MakeCoreStates(ID3D11Device* device) {
    CoreStates s;

    // Bilinear clamp sampler. MaxLOD = FLT_MAX, comparison never.
    D3D11_SAMPLER_DESC sd = {};
    sd.Filter = D3D11_FILTER_MIN_MAG_MIP_LINEAR;
    sd.AddressU = D3D11_TEXTURE_ADDRESS_CLAMP;
    sd.AddressV = D3D11_TEXTURE_ADDRESS_CLAMP;
    sd.AddressW = D3D11_TEXTURE_ADDRESS_CLAMP;
    sd.ComparisonFunc = D3D11_COMPARISON_NEVER;
    sd.MaxLOD = std::numeric_limits<float>::max();
    CheckHr(device->CreateSamplerState(&sd, s.sampler.GetAddressOf()), "CreateSamplerState");

    s.cbuf = MakeDynamicConstantBuffer(device, kLayerCBBytes, "CreateBuffer LayerCB");
    s.shaderFxCb =
        MakeDynamicConstantBuffer(device, kFxContextBytes, "CreateBuffer shader_fx ctx");
    s.shaderFxParamsCb =
        MakeDynamicConstantBuffer(device, kFxParamsBufferBytes, "CreateBuffer shader_fx params");
    s.rangeCb[0] = MakeRangeBuffer(device, 0.0f);
    s.rangeCb[1] = MakeRangeBuffer(device, 1.0f);

    // Premultiplied-alpha blend.
    D3D11_BLEND_DESC bl = {};
    auto& rt = bl.RenderTarget[0];
    rt.BlendEnable = TRUE;
    rt.SrcBlend = D3D11_BLEND_ONE;
    rt.DestBlend = D3D11_BLEND_INV_SRC_ALPHA;
    rt.BlendOp = D3D11_BLEND_OP_ADD;
    rt.SrcBlendAlpha = D3D11_BLEND_ONE;
    rt.DestBlendAlpha = D3D11_BLEND_INV_SRC_ALPHA;
    rt.BlendOpAlpha = D3D11_BLEND_OP_ADD;
    rt.RenderTargetWriteMask = D3D11_COLOR_WRITE_ENABLE_ALL;
    CheckHr(device->CreateBlendState(&bl, s.blend.GetAddressOf()), "CreateBlendState alpha");

    // Blend disabled but writes enabled (the default has WriteMask=0).
    D3D11_BLEND_DESC blNone = {};
    blNone.RenderTarget[0].RenderTargetWriteMask = D3D11_COLOR_WRITE_ENABLE_ALL;
    CheckHr(device->CreateBlendState(&blNone, s.blendNone.GetAddressOf()),
            "CreateBlendState none");

    // Weighted additive blend (factor = 1/N) for the accumulator.
    D3D11_BLEND_DESC bla = {};
    auto& rtAdd = bla.RenderTarget[0];
    rtAdd.BlendEnable = TRUE;
    rtAdd.SrcBlend = D3D11_BLEND_BLEND_FACTOR;
    rtAdd.DestBlend = D3D11_BLEND_ONE;
    rtAdd.BlendOp = D3D11_BLEND_OP_ADD;
    rtAdd.SrcBlendAlpha = D3D11_BLEND_BLEND_FACTOR;
    rtAdd.DestBlendAlpha = D3D11_BLEND_ONE;
    rtAdd.BlendOpAlpha = D3D11_BLEND_OP_ADD;
    rtAdd.RenderTargetWriteMask = D3D11_COLOR_WRITE_ENABLE_ALL;
    CheckHr(device->CreateBlendState(&bla, s.blendAdd.GetAddressOf()), "CreateBlendState add");

    // Default state plus scissor; no culling for the full-screen triangle.
    D3D11_RASTERIZER_DESC rsd = {};
    rsd.FillMode = D3D11_FILL_SOLID;
    rsd.CullMode = D3D11_CULL_NONE;
    rsd.ScissorEnable = TRUE;
    rsd.DepthClipEnable = TRUE;
    CheckHr(device->CreateRasterizerState(&rsd, s.rsScissor.GetAddressOf()),
            "CreateRasterizerState scissor");
    return s;
}

bool UploadBytes(ID3D11DeviceContext* ctx, ID3D11Buffer* buffer, const void* data, size_t size) {
    D3D11_MAPPED_SUBRESOURCE mapped = {};
    if (FAILED(ctx->Map(buffer, 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped))) return false;
    std::memcpy(mapped.pData, data, size);
    ctx->Unmap(buffer, 0);
    return true;
}

bool UploadLayerCB(ID3D11DeviceContext* ctx, ID3D11Buffer* buffer, const LayerCB& cb) {
    return UploadBytes(ctx, buffer, &cb, sizeof(cb));
}

bool UploadFxContext(ID3D11DeviceContext* ctx, ID3D11Buffer* buffer, const FxContext& cb) {
    return UploadBytes(ctx, buffer, &cb, sizeof(cb));
}

} // namespace windowrec
