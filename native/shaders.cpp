#include <windows.h>

#include "shaders.h"

#include <cstddef>
#include <cstdio>
#include <stdexcept>
#include <string>

#include <d3dcompiler.h>
#include <wrl/client.h>

#include "preview_shaders_dxbc.inc"

namespace windowrec {
namespace {

std::string HrText(HRESULT hr) {
    char buf[32];
    _snprintf_s(buf, sizeof(buf), _TRUNCATE, "HRESULT 0x%08X", static_cast<unsigned>(hr));
    return buf;
}

std::string BlobBytes(ID3DBlob* blob) {
    if (!blob) return std::string();
    return std::string(static_cast<const char*>(blob->GetBufferPointer()), blob->GetBufferSize());
}

Microsoft::WRL::ComPtr<ID3DBlob> CompileStage(const std::string& hlsl, const char* entry,
                                              const char* profile, bool layerModels) {
    Microsoft::WRL::ComPtr<ID3DBlob> code;
    Microsoft::WRL::ComPtr<ID3DBlob> errors;
    D3D_SHADER_MACRO macros[2] = {{"LAYER_MODELS", "1"}, {nullptr, nullptr}};
    const HRESULT hr = D3DCompile(hlsl.data(), hlsl.size(), "shaders.hlsl",
                                  layerModels ? macros : nullptr, nullptr, entry, profile,
                                  D3DCOMPILE_OPTIMIZATION_LEVEL3, 0, &code, &errors);
    if (FAILED(hr) || !code) {
        throw std::runtime_error(std::string("shaders.hlsl : ") + entry +
                                 (layerModels ? "_models" : "") + " failed (" + HrText(hr) +
                                 ")\n" + BlobBytes(errors.Get()));
    }
    return code;
}

template <typename Shader, typename Factory>
Microsoft::WRL::ComPtr<Shader> CreateShader(const std::string& hlsl, const char* entry,
                                            const char* profile, bool layerModels,
                                            Factory factory) {
    const auto blob = CompileStage(hlsl, entry, profile, layerModels);
    Microsoft::WRL::ComPtr<Shader> shader;
    const HRESULT hr = factory(blob->GetBufferPointer(), blob->GetBufferSize(), nullptr,
                               shader.GetAddressOf());
    if (FAILED(hr) || !shader) {
        throw std::runtime_error(std::string("CreateShader ") + entry + " failed (" + HrText(hr) +
                                 ")");
    }
    return shader;
}

} // namespace

CompositorShaders CompileCompositorShaders(ID3D11Device* device, const std::string& hlsl) {
    CompositorShaders s;
    auto vsFactory = [&](const void* data, SIZE_T size, ID3D11ClassLinkage* linkage,
                         ID3D11VertexShader** out) {
        return device->CreateVertexShader(data, size, linkage, out);
    };
    auto psFactory = [&](const void* data, SIZE_T size, ID3D11ClassLinkage* linkage,
                         ID3D11PixelShader** out) {
        return device->CreatePixelShader(data, size, linkage, out);
    };
    s.vsMain = CreateShader<ID3D11VertexShader>(hlsl, "vs_main", "vs_5_0", false, vsFactory);
    s.psMain = CreateShader<ID3D11PixelShader>(hlsl, "ps_main", "ps_5_0", false, psFactory);
    s.psMainModels = CreateShader<ID3D11PixelShader>(hlsl, "ps_main", "ps_5_0", true, psFactory);
    s.vsFs = CreateShader<ID3D11VertexShader>(hlsl, "vs_fs", "vs_5_0", false, vsFactory);
    s.psY = CreateShader<ID3D11PixelShader>(hlsl, "ps_y", "ps_5_0", false, psFactory);
    s.psUv = CreateShader<ID3D11PixelShader>(hlsl, "ps_uv", "ps_5_0", false, psFactory);
    s.psBlur = CreateShader<ID3D11PixelShader>(hlsl, "ps_blur", "ps_5_0", false, psFactory);
    s.psTex = CreateShader<ID3D11PixelShader>(hlsl, "ps_tex", "ps_5_0", false, psFactory);
    s.psKawaseDown =
        CreateShader<ID3D11PixelShader>(hlsl, "ps_kawase_down", "ps_5_0", false, psFactory);
    s.psKawaseUp =
        CreateShader<ID3D11PixelShader>(hlsl, "ps_kawase_up", "ps_5_0", false, psFactory);
    return s;
}

CompositorShaders CompilePreviewShaders(ID3D11Device* device, const std::string& hlsl) {
    CompositorShaders s;
    auto vsFactory = [&](const void* data, SIZE_T size, ID3D11ClassLinkage* linkage,
                         ID3D11VertexShader** out) {
        return device->CreateVertexShader(data, size, linkage, out);
    };
    auto psFactory = [&](const void* data, SIZE_T size, ID3D11ClassLinkage* linkage,
                         ID3D11PixelShader** out) {
        return device->CreatePixelShader(data, size, linkage, out);
    };
    s.vsMain = CreateShader<ID3D11VertexShader>(hlsl, "vs_main", "vs_5_0", false, vsFactory);
    s.psMain = CreateShader<ID3D11PixelShader>(hlsl, "ps_main", "ps_5_0", false, psFactory);
    s.psY = CreateShader<ID3D11PixelShader>(hlsl, "ps_y", "ps_5_0", false, psFactory);
    s.psUv = CreateShader<ID3D11PixelShader>(hlsl, "ps_uv", "ps_5_0", false, psFactory);
    return s;
}

CompositorShaders CreatePreviewShadersFromDxbc(ID3D11Device* device) {
    CompositorShaders s;
    auto makeVs = [&](const unsigned char* data, size_t size) {
        Microsoft::WRL::ComPtr<ID3D11VertexShader> shader;
        if (FAILED(device->CreateVertexShader(data, size, nullptr, shader.GetAddressOf())) ||
            !shader) {
            throw std::runtime_error("CreateVertexShader from precompiled DXBC failed");
        }
        return shader;
    };
    auto makePs = [&](const unsigned char* data, size_t size) {
        Microsoft::WRL::ComPtr<ID3D11PixelShader> shader;
        if (FAILED(device->CreatePixelShader(data, size, nullptr, shader.GetAddressOf())) ||
            !shader) {
            throw std::runtime_error("CreatePixelShader from precompiled DXBC failed");
        }
        return shader;
    };
    s.vsMain = makeVs(kPreview_vs_main, kPreview_vs_mainSize);
    s.psMain = makePs(kPreview_ps_main, kPreview_ps_mainSize);
    s.psMainModels = makePs(kPreview_ps_main_models, kPreview_ps_main_modelsSize);
    s.psY = makePs(kPreview_ps_y, kPreview_ps_ySize);
    s.psUv = makePs(kPreview_ps_uv, kPreview_ps_uvSize);
    return s;
}

} // namespace windowrec
