#pragma once

#include <chrono>
#include <cstdint>
#include <mutex>
#include <optional>
#include <vector>

namespace windowrec {

constexpr uint32_t kRingSlots = 8;
constexpr int64_t kLostSlotAfterMs = 1000;

struct SharedFrame {
    uint64_t gen = 0;
    uint32_t slot = 0;
    uint64_t handle = 0;
    uint32_t width = 0;
    uint32_t height = 0;
    uint32_t clipIndex = 0;
    double sourceTimeSec = 0.0;
};

// SlotBook: tracks which preview shared-texture ring slot is ready and which
// ones Chromium still holds (claim/take/release, lost detection after 1 s).
class SlotBook {
public:
    // Free slot first (round-robin from last taken); else the ready frame's
    // slot (dropped as stale); false when every slot is held.
    bool Claim(uint32_t slots, uint32_t* outSlot);

    // True when the oldest held slot has been held >= 1 s.
    bool Lost(std::chrono::steady_clock::time_point now) const;

    void Publish(const SharedFrame& frame);

    // Ready frame if newer than sinceGen, marking its slot held until release.
    std::optional<SharedFrame> Take(uint64_t sinceGen,
                                    std::chrono::steady_clock::time_point now);

    // Releases matching slot/gen; mismatched generations are ignored.
    void Release(uint32_t slot, uint64_t gen);

    void ClearReady() { ready_.reset(); }

private:
    struct Held {
        uint32_t slot;
        uint64_t gen;
        std::chrono::steady_clock::time_point since;
    };
    std::optional<SharedFrame> ready_;
    std::vector<Held> held_;
    uint32_t next_ = 0;
};

struct FramePacket {
    uint64_t gen = 0;
    uint32_t width = 0;
    uint32_t height = 0;
    std::vector<uint8_t> rgba;
};

// Latest composed preview frame for readFrame: publish replaces, take returns a
// copy only when newer than sinceGen (idle path avoids copying).
class FrameStore {
public:
    uint64_t Publish(uint32_t width, uint32_t height, const std::vector<uint8_t>& rgba);
    std::optional<FramePacket> Take(uint64_t sinceGen) const;
    void Clear();
    uint64_t CurrentGen() const;

private:
    mutable std::mutex mutex_;
    std::optional<FramePacket> latest_;
    uint64_t gen_ = 0;
};

} // namespace windowrec
