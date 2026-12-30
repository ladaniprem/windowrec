#pragma once

#include <d3d11.h>
#include <d3d11_1.h>
#include <d3d11_4.h>
#include <optional>
#include <string>
#include <wrl/client.h>

namespace windowrec {

// Which backend executes the pipeline: hardware rasterizer + D3D11VA decode, or
// WARP rasterizer + software decode (cpu_frames_windows).
enum class Backend {
    Hardware,
    Cpu,
};

// The single D3D11 device used by the native compositor. Mirrors d3d_windows.rs.
struct Gpu {
    Microsoft::WRL::ComPtr<ID3D11Device> device;
    Microsoft::WRL::ComPtr<ID3D11DeviceContext> context;
    D3D_FEATURE_LEVEL featureLevel = D3D_FEATURE_LEVEL_11_0;
    Backend backend = Backend::Hardware;

    // Strict hardware device (tests/goldens): throws on failure, never falls back.
    static Gpu Create(bool debug);

    // Production device: hardware if possible, else CPU backend, with diagnostics.
    static Gpu CreateAuto(bool debug);

    // Cached probe of the backend this machine will get, without creating a view.
    static std::optional<Backend> Probe();

    // Device for the requested backend; throws std::runtime_error with actionable text.
    static Gpu CreateBackend(Backend backend, bool debug);
};

} // namespace windowrec
