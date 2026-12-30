#pragma once

#include <string>

#include <d3d11.h>
#include <wrl/client.h>

namespace windowrec {

// All pipeline shaders compiled from shaders.hlsl on a D3D11 device.
struct CompositorShaders {
    Microsoft::WRL::ComPtr<ID3D11VertexShader> vsMain;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> psMain;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> psMainModels;
    Microsoft::WRL::ComPtr<ID3D11VertexShader> vsFs;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> psY;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> psUv;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> psBlur;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> psTex;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> psKawaseDown;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> psKawaseUp;
};

// Compiles the ten shader stages from `hlsl` (shaders.hlsl) for `device`:
// vs_main (vs_5_0), ps_main and ps_main with LAYER_MODELS=1 (ps_5_0), vs_fs
// (vs_5_0), ps_y, ps_uv, ps_blur, ps_tex, ps_kawase_down, ps_kawase_up (ps_5_0).
// Throws std::runtime_error with the FXC log if any stage fails.
CompositorShaders CompileCompositorShaders(ID3D11Device* device, const std::string& hlsl);

// Preview-only subset (vs_main, ps_main, ps_y, ps_uv) for the live video path.
CompositorShaders CompilePreviewShaders(ID3D11Device* device, const std::string& hlsl);

// Creates the preview subset from build-time precompiled DXBC (no FXC at runtime).
CompositorShaders CreatePreviewShadersFromDxbc(ID3D11Device* device);

} // namespace windowrec
