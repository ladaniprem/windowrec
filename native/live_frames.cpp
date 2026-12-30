#include "live_frames.h"

#include <algorithm>

namespace windowrec {

bool SlotBook::Claim(uint32_t slots, uint32_t* outSlot) {
    if (slots == 0) return false;
    const bool hasReady = ready_.has_value();
    const uint32_t readySlot = hasReady ? ready_->slot : 0;
    auto isHeld = [&](uint32_t slot) {
        for (const Held& h : held_) {
            if (h.slot == slot) return true;
        }
        return false;
    };
    uint32_t chosen = 0;
    bool found = false;
    for (uint32_t i = 0; i < slots; ++i) {
        const uint32_t slot = (next_ + i) % slots;
        if (!isHeld(slot) && (!hasReady || slot != readySlot)) {
            chosen = slot;
            found = true;
            break;
        }
    }
    if (!found) {
        if (hasReady) {
            chosen = ready_->slot;
            ready_.reset();
            found = true;
        } else {
            return false;
        }
    }
    next_ = (chosen + 1) % slots;
    if (outSlot) *outSlot = chosen;
    return true;
}

bool SlotBook::Lost(std::chrono::steady_clock::time_point now) const {
    if (held_.empty()) return false;
    const auto elapsed = std::chrono::duration_cast<std::chrono::milliseconds>(now - held_[0].since);
    return elapsed.count() >= kLostSlotAfterMs;
}

void SlotBook::Publish(const SharedFrame& frame) { ready_ = frame; }

std::optional<SharedFrame> SlotBook::Take(uint64_t sinceGen,
                                          std::chrono::steady_clock::time_point now) {
    if (!ready_ || ready_->gen <= sinceGen) return std::nullopt;
    const SharedFrame frame = *ready_;
    ready_.reset();
    held_.push_back(Held{frame.slot, frame.gen, now});
    return frame;
}

void SlotBook::Release(uint32_t slot, uint64_t gen) {
    held_.erase(std::remove_if(held_.begin(), held_.end(),
                               [&](const Held& h) { return h.slot == slot && h.gen == gen; }),
                held_.end());
}

uint64_t FrameStore::Publish(uint32_t width, uint32_t height, const std::vector<uint8_t>& rgba) {
    std::lock_guard<std::mutex> lock(mutex_);
    ++gen_;
    FramePacket packet;
    packet.gen = gen_;
    packet.width = width;
    packet.height = height;
    packet.rgba = rgba;
    latest_ = std::move(packet);
    return gen_;
}

std::optional<FramePacket> FrameStore::Take(uint64_t sinceGen) const {
    std::lock_guard<std::mutex> lock(mutex_);
    if (!latest_ || latest_->gen <= sinceGen) return std::nullopt;
    return *latest_;
}

void FrameStore::Clear() {
    std::lock_guard<std::mutex> lock(mutex_);
    latest_.reset();
}

uint64_t FrameStore::CurrentGen() const {
    std::lock_guard<std::mutex> lock(mutex_);
    return gen_;
}

} // namespace windowrec
