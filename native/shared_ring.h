#pragma once

#include <array>
#include <cstdint>
#include <optional>

#include "d3d_windows.h"
#include "live_frames.h"

namespace windowrec {


// D3D11 shared textures for the live preview: the render thread copies the
// composed frame into one slot and hands Chromium the NT handle to import.
class SharedRing {
public:
    struct SlotTexture {
        Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
        HANDLE handle = nullptr;
        uint32_t width = 0;
        uint32_t height = 0;

        SlotTexture() = default;
        SlotTexture(const SlotTexture&) = delete;
        SlotTexture& operator=(const SlotTexture&) = delete;
        SlotTexture(SlotTexture&& other) noexcept;
        SlotTexture& operator=(SlotTexture&& other) noexcept;
        ~SlotTexture();
        void CloseHandleIfAny();
    };

    explicit SharedRing(const Gpu& gpu);

    // Copies `src` (width x height, RGBA8) into `slot`, waits for the GPU copy to
    // finish, and returns the slot texture's shared NT handle. Throws
    // std::runtime_error if slot is out of range, the copy fails, or the GPU does
    // not finish within 500 ms.
    uint64_t Write(uint32_t slot, ID3D11Texture2D* src, uint32_t width, uint32_t height);

private:
    Microsoft::WRL::ComPtr<ID3D11Device> device_;
    Microsoft::WRL::ComPtr<ID3D11DeviceContext> context_;
    Microsoft::WRL::ComPtr<ID3D11Query> copied_;
    std::array<std::optional<SlotTexture>, kRingSlots> slots_;
};

} // namespace windowrec
