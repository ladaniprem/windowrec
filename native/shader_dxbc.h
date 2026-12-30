#pragma once

#include <cstdint>
#include <string>
#include <vector>

namespace windowrec {

// DXBC bytecode for the two effect passes, ready for CreateVertexShader /
// CreatePixelShader (mirrors shader_fx::CompiledFx).
struct CompiledFx {
    std::vector<uint8_t> vs;
    std::vector<uint8_t> ps;
};

// Compiles HLSL source for `entry`/`profile` with D3DCompile at optimization
// level 3 (source name "effect.hlsl"). Throws std::runtime_error carrying the
// compiler's error log on failure.
std::vector<uint8_t> CompileHlsl(const std::string& hlsl, const std::string& entry,
                                 const std::string& profile);

// Compiles `fx_vs`/`vs_5_0` then `fx_fs`/`ps_5_0` from the translated HLSL.
CompiledFx CompileFxHlsl(const std::string& hlsl);

} // namespace windowrec
