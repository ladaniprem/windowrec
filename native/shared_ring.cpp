#include "shared_ring.h"

#include <chrono>
#include <cstdio>
#include <stdexcept>
#include <string>
#include <thread>

#include <dxgi1_2.h>

namespace windowrec {
namespace {

constexpr auto kCopyTimeout = std::chrono::milliseconds(500);

std::string HrText(HRESULT hr) {
    char buf[32];
    _snprintf_s(buf, sizeof(buf), _TRUNCATE, "HRESULT 0x%08X", static_cast<unsigned>(hr));
    return buf;
}

void CheckHr(HRESULT hr, const char* what) {
    if (FAILED(hr)) throw std::runtime_error(std::string(what) + " (" + HrText(hr) + ")");
}

SharedRing::SlotTexture CreateSlot(ID3D11Device* device, uint32_t width, uint32_t height) {
    D3D11_TEXTURE2D_DESC desc = {};
    desc.Width = width;
    desc.Height = height;
    desc.MipLevels = 1;
    desc.ArraySize = 1;
    // Same format as the composed render target: CopyResource without conversion.
    desc.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    desc.SampleDesc.Count = 1;
    desc.SampleDesc.Quality = 0;
    desc.Usage = D3D11_USAGE_DEFAULT;
    desc.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
    desc.CPUAccessFlags = 0;
    // NT handle is what Electron imports; no keyed mutex because Write waits for
    // the copy to finish before handing the handle out.
    desc.MiscFlags = static_cast<UINT>(D3D11_RESOURCE_MISC_SHARED | D3D11_RESOURCE_MISC_SHARED_NTHANDLE);

    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    CheckHr(device->CreateTexture2D(&desc, nullptr, tex.GetAddressOf()), "CreateTexture2D");

    Microsoft::WRL::ComPtr<IDXGIResource1> resource;
    CheckHr(tex.As(&resource), "ID3D11Texture2D -> IDXGIResource1");
    HANDLE handle = nullptr;
    CheckHr(resource->CreateSharedHandle(nullptr, DXGI_SHARED_RESOURCE_READ | DXGI_SHARED_RESOURCE_WRITE,
                                         nullptr, &handle),
            "CreateSharedHandle");

    SharedRing::SlotTexture slot;
    slot.tex = tex;
    slot.handle = handle;
    slot.width = width;
    slot.height = height;
    return slot;
}

} // namespace

SharedRing::SlotTexture::SlotTexture(SlotTexture&& other) noexcept
    : tex(std::move(other.tex)), handle(other.handle), width(other.width), height(other.height) {
    other.handle = nullptr;
}

SharedRing::SlotTexture& SharedRing::SlotTexture::operator=(SlotTexture&& other) noexcept {
    if (this != &other) {
        CloseHandleIfAny();
        tex = std::move(other.tex);
        handle = other.handle;
        width = other.width;
        height = other.height;
        other.handle = nullptr;
    }
    return *this;
}

SharedRing::SlotTexture::~SlotTexture() { CloseHandleIfAny(); }

void SharedRing::SlotTexture::CloseHandleIfAny() {
    if (handle) {
        // Electron imports a duplicate handle: closing ours does not take away
        // a frame Chromium still displays.
        ::CloseHandle(handle);
        handle = nullptr;
    }
}

SharedRing::SharedRing(const Gpu& gpu) {
    D3D11_QUERY_DESC desc = {};
    desc.Query = D3D11_QUERY_EVENT;
    desc.MiscFlags = 0;
    CheckHr(gpu.device->CreateQuery(&desc, copied_.GetAddressOf()), "CreateQuery(D3D11_QUERY_EVENT)");
    device_ = gpu.device;
    context_ = gpu.context;
}

uint64_t SharedRing::Write(uint32_t slot, ID3D11Texture2D* src, uint32_t width, uint32_t height) {
    if (slot >= kRingSlots) {
        throw std::runtime_error("SharedRing slot out of range: " + std::to_string(slot));
    }
    auto& entry = slots_[slot];
    if (!entry || entry->width != width || entry->height != height) {
        entry.emplace(CreateSlot(device_.Get(), width, height));
    }
    SlotTexture& target = *entry;
    context_->CopyResource(target.tex.Get(), src);
    context_->End(copied_.Get());
    context_->Flush();

    const auto deadline = std::chrono::steady_clock::now() + kCopyTimeout;
    while (true) {
        BOOL done = FALSE;
        HRESULT hr = context_->GetData(copied_.Get(), &done, sizeof(done),
                                       static_cast<UINT>(D3D11_ASYNC_GETDATA_DONOTFLUSH));
        CheckHr(hr, "GetData(copy query)");
        if (done) break;
        if (std::chrono::steady_clock::now() > deadline) {
            throw std::runtime_error("the GPU did not finish copying the frame within 500 ms");
        }
        std::this_thread::yield();
    }
    return static_cast<uint64_t>(reinterpret_cast<uintptr_t>(target.handle));
}

} // namespace windowrec
