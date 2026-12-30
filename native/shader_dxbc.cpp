#include <windows.h>

#include "shader_dxbc.h"

#include <cstdio>
#include <stdexcept>
#include <string>

#include <d3dcompiler.h>
#include <wrl/client.h>

namespace windowrec {
namespace {

std::string HrText(HRESULT hr) {
    char buf[32];
    _snprintf_s(buf, sizeof(buf), _TRUNCATE, "HRESULT 0x%08X",
                static_cast<unsigned>(hr));
    return buf;
}

std::string BlobBytes(ID3DBlob* blob) {
    if (!blob) return std::string();
    const auto* data = static_cast<const char*>(blob->GetBufferPointer());
    return std::string(data, blob->GetBufferSize());
}

} // namespace

std::vector<uint8_t> CompileHlsl(const std::string& hlsl, const std::string& entry,
                                 const std::string& profile) {
    Microsoft::WRL::ComPtr<ID3DBlob> code;
    Microsoft::WRL::ComPtr<ID3DBlob> errors;
    const HRESULT hr = D3DCompile(hlsl.data(), hlsl.size(), "effect.hlsl", nullptr, nullptr,
                                  entry.c_str(), profile.c_str(),
                                  D3DCOMPILE_OPTIMIZATION_LEVEL3, 0, &code, &errors);
    if (SUCCEEDED(hr) && code) {
        const auto* begin = static_cast<const uint8_t*>(code->GetBufferPointer());
        return std::vector<uint8_t>(begin, begin + code->GetBufferSize());
    }
    throw std::runtime_error(entry + ": " + HrText(hr) + "\n" + BlobBytes(errors.Get()));
}

CompiledFx CompileFxHlsl(const std::string& hlsl) {
    CompiledFx compiled;
    compiled.vs = CompileHlsl(hlsl, "fx_vs", "vs_5_0");
    compiled.ps = CompileHlsl(hlsl, "fx_fs", "ps_5_0");
    return compiled;
}

} // namespace windowrec
