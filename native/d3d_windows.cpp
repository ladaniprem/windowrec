#include "d3d_windows.h"

#include <iomanip>
#include <sstream>
#include <stdexcept>

namespace windowrec {
namespace {

D3D_DRIVER_TYPE DriverFor(Backend backend) {
    return backend == Backend::Hardware ? D3D_DRIVER_TYPE_HARDWARE : D3D_DRIVER_TYPE_WARP;
}

// WARP refuses VIDEO_SUPPORT (DXGI_ERROR_UNSUPPORTED): that flag is meaningful only
// on the hardware device where it gates D3D11VA.
D3D11_CREATE_DEVICE_FLAG BaseFlags(Backend backend) {
    if (backend == Backend::Hardware) {
        return static_cast<D3D11_CREATE_DEVICE_FLAG>(
            D3D11_CREATE_DEVICE_VIDEO_SUPPORT | D3D11_CREATE_DEVICE_BGRA_SUPPORT);
    }
    return D3D11_CREATE_DEVICE_BGRA_SUPPORT;
}

std::string HrText(HRESULT hr) {
    std::ostringstream os;
    os << "HRESULT 0x" << std::uppercase << std::hex << std::setw(8) << std::setfill('0')
       << static_cast<unsigned long>(hr);
    return os.str();
}

bool TryCreate(D3D_DRIVER_TYPE driver, UINT flags, Microsoft::WRL::ComPtr<ID3D11Device>* device,
               Microsoft::WRL::ComPtr<ID3D11DeviceContext>* context,
               D3D_FEATURE_LEVEL* got, HRESULT* hrOut, std::string* error) {
    const D3D_FEATURE_LEVEL levels[] = {D3D_FEATURE_LEVEL_11_1, D3D_FEATURE_LEVEL_11_0};
    D3D_FEATURE_LEVEL featureLevel = D3D_FEATURE_LEVEL_11_0;
    HRESULT hr = D3D11CreateDevice(
        nullptr, driver, nullptr, flags, levels,
        static_cast<UINT>(sizeof(levels) / sizeof(levels[0])), D3D11_SDK_VERSION,
        device->GetAddressOf(), &featureLevel, context->GetAddressOf());
    if (hrOut) *hrOut = hr;
    if (FAILED(hr) || !*device || !*context) {
        if (error) *error = SUCCEEDED(hr) ? "D3D11CreateDevice returned no device (E_UNEXPECTED)"
                                          : HrText(hr);
        return false;
    }
    if (got) *got = featureLevel;
    return true;
}

// Actionable failure text: re-probe to distinguish "adapter present, decoder missing"
// from "no feature-level 11_0 adapter at all".
std::string Diagnose(HRESULT hr) {
    Microsoft::WRL::ComPtr<ID3D11Device> probeDevice;
    Microsoft::WRL::ComPtr<ID3D11DeviceContext> probeContext;
    D3D_FEATURE_LEVEL probeLevel = D3D_FEATURE_LEVEL_11_0;
    std::string probeErr;
    if (TryCreate(D3D_DRIVER_TYPE_HARDWARE, D3D11_CREATE_DEVICE_BGRA_SUPPORT, &probeDevice,
                  &probeContext, &probeLevel, nullptr, &probeErr)) {
        return "this display adapter has no D3D11 video decoder (" + HrText(hr) +
               "). WindowRec decodes every preview and export frame with D3D11VA on the same "
               "device it composites with, so the decoder is not optional and there is no CPU "
               "path behind it. Remote Desktop sessions and VMs without GPU passthrough land "
               "here: run on the physical machine, or update the display driver.";
    }
    return "no Direct3D 11 feature level 11_0 display adapter (" + HrText(hr) +
           "). WindowRec's compositor requires one for both preview and export. Update the "
           "display driver, or run on a machine with a GPU that reaches feature level 11_0.";
}

} // namespace

Gpu Gpu::Create(bool debug) { return CreateBackend(Backend::Hardware, debug); }

Gpu Gpu::CreateAuto(bool debug) {
    std::string hwErr;
    try {
        return CreateBackend(Backend::Hardware, debug);
    } catch (const std::exception& e) {
        hwErr = e.what();
    }
    fprintf(stderr, "[d3d] hardware backend unavailable (%s) - falling back to the CPU backend\n",
            hwErr.c_str());
    try {
        return CreateBackend(Backend::Cpu, debug);
    } catch (const std::exception& cpuErr) {
        throw std::runtime_error(hwErr + " (software fallback also failed: " + cpuErr.what() + ")");
    }
}

std::optional<Backend> Gpu::Probe() {
    static const std::optional<Backend> probed = []() -> std::optional<Backend> {
        for (Backend backend : {Backend::Hardware, Backend::Cpu}) {
            try {
                CreateBackend(backend, false);
                return backend;
            } catch (const std::exception&) {
            }
        }
        return std::nullopt;
    }();
    return probed;
}

Gpu Gpu::CreateBackend(Backend backend, bool debug) {
    UINT flags = static_cast<UINT>(BaseFlags(backend));
    if (debug) flags |= D3D11_CREATE_DEVICE_DEBUG;

    Microsoft::WRL::ComPtr<ID3D11Device> device;
    Microsoft::WRL::ComPtr<ID3D11DeviceContext> context;
    D3D_FEATURE_LEVEL got = D3D_FEATURE_LEVEL_11_0;
    HRESULT createHr = E_FAIL;
    std::string err;
    if (!TryCreate(DriverFor(backend), flags, &device, &context, &got, &createHr, &err)) {
        if (backend == Backend::Cpu) {
            throw std::runtime_error("WARP (software rasterizer) unavailable on this host: " + err);
        }
        throw std::runtime_error(Diagnose(createHr));
    }
    if (got < D3D_FEATURE_LEVEL_11_0) {
        throw std::runtime_error("feature level obtained < 11_0");
    }

    if (backend == Backend::Hardware) {
        Microsoft::WRL::ComPtr<ID3D11VideoDevice> videoDevice;
        Microsoft::WRL::ComPtr<ID3D11VideoContext> videoContext;
        if (FAILED(device.As(&videoDevice))) {
            throw std::runtime_error("D3D11 video device unavailable");
        }
        if (FAILED(context.As(&videoContext))) {
            throw std::runtime_error("D3D11 video context unavailable");
        }
    }

    // Multithread-protected: FFmpeg decodes on its thread while the compositor renders.
    Microsoft::WRL::ComPtr<ID3D11Multithread> mt;
    if (FAILED(context.As(&mt))) {
        throw std::runtime_error("D3D11 multithread interface unavailable");
    }
    mt->SetMultithreadProtected(TRUE);
    if (!mt->GetMultithreadProtected()) {
        throw std::runtime_error("SetMultithreadProtected(TRUE) did not stick");
    }

    Gpu gpu;
    gpu.device = device;
    gpu.context = context;
    gpu.featureLevel = got;
    gpu.backend = backend;
    return gpu;
}

} // namespace windowrec
