#include "live_state.h"

#include <algorithm>
#include <cctype>
#include <chrono>
#include <cmath>
#include <cstdlib>

namespace windowrec {

float ParseHexColor(const std::string& text, std::array<float, 4>* out) {
    size_t begin = text.find_first_not_of(" \t\r\n");
    size_t end = text.find_last_not_of(" \t\r\n");
    if (begin == std::string::npos) return 0.0f;
    std::string h = text.substr(begin, end - begin + 1);
    if (!h.empty() && h[0] == '#') h.erase(0, 1);
    if (h.size() != 6) return 0.0f;
    for (char c : h) {
        if (!std::isxdigit(static_cast<unsigned char>(c))) return 0.0f;
    }
    auto byte = [&](size_t at) {
        return static_cast<float>(std::strtoul(h.substr(at, 2).c_str(), nullptr, 16) / 255.0);
    };
    if (out) *out = {byte(0), byte(2), byte(4), 1.0f};
    return 1.0f;
}

uint32_t WebcamShapeCode(const std::string& shape) {
    if (shape == "rectangle") return 0;
    if (shape == "circle") return 1;
    if (shape == "square") return 2;
    return 3;
}

LiveState::LiveState() = default;

void LiveState::SetRect(uint32_t w, uint32_t h) {
    std::lock_guard<std::mutex> lock(mutex_);
    previewSize_ = {std::max(1u, w), std::max(1u, h)};
}

std::pair<uint32_t, uint32_t> LiveState::Rect() const {
    std::lock_guard<std::mutex> lock(mutex_);
    return previewSize_;
}

uint64_t LiveState::PublishFrame(uint32_t width, uint32_t height,
                                 const std::vector<uint8_t>& rgba) {
    const uint64_t gen = frameStore_.Publish(width, height, rgba);
    frameGen_.store(gen, std::memory_order_relaxed);
    return gen;
}

std::optional<FramePacket> LiveState::LatestFrame() const {
    return frameStore_.Take(0);
}

std::optional<FramePacket> LiveState::LatestFrameSince(uint64_t sinceGen) const {
    return frameStore_.Take(sinceGen);
}

void LiveState::ClearFrame() { frameStore_.Clear(); }

bool LiveState::SetSharedFrames(bool enabled) {
    const bool on = enabled;
    const bool was = sharedFrames_.exchange(on, std::memory_order_relaxed);
    if (was != on) {
        if (!on) {
            std::lock_guard<std::mutex> lock(mutex_);
            slotBook_.ClearReady();
        }
        republish_.store(true, std::memory_order_relaxed);
    }
    return on;
}

bool LiveState::SharedFramesEnabled() const {
    return sharedFrames_.load(std::memory_order_relaxed);
}

bool LiveState::ClaimSharedSlot(uint32_t slots, uint32_t* outSlot) {
    std::lock_guard<std::mutex> lock(mutex_);
    return slotBook_.Claim(slots, outSlot);
}

void LiveState::PublishSharedFrame(const SharedFrame& frame) {
    std::lock_guard<std::mutex> lock(mutex_);
    slotBook_.Publish(frame);
}

std::optional<SharedFrame> LiveState::TakeSharedFrame(uint64_t sinceGen) {
    std::lock_guard<std::mutex> lock(mutex_);
    return slotBook_.Take(sinceGen, std::chrono::steady_clock::now());
}

void LiveState::ReleaseSharedFrame(uint32_t slot, uint64_t gen) {
    std::lock_guard<std::mutex> lock(mutex_);
    slotBook_.Release(slot, gen);
}

void LiveState::SetParamBool(const std::string& key, bool value) {
    std::lock_guard<std::mutex> lock(mutex_);
    if (key == "webcamMirror") params_.webcamMirror = value;
    else if (key == "cursorShow") params_.cursorShow = value;
    else if (key == "cursorAutoHide") params_.cursorAutoHide = value;
    else if (key == "cursorModel3d") params_.cursorModel3d = value;
}

void LiveState::SetParamNum(const std::string& key, double value) {
    std::lock_guard<std::mutex> lock(mutex_);
    const float v = static_cast<float>(value);
    if (key == "shadow") params_.shadowScale = std::max(0.0f, v);
    else if (key == "roundness") params_.radiusScale = std::max(0.0f, v);
    else if (key == "motionBlur") {
        params_.mblurTaps =
            static_cast<uint32_t>(std::lround(1.0 + std::clamp(value, 0.0, 1.0) * 15.0));
    } else if (key == "padding") params_.padding = std::clamp(v, 0.0f, 1.0f);
    else if (key == "backgroundBlur") params_.bgBlur = std::clamp(v, 0.0f, 1.0f);
    else if (key == "webcamSize") params_.webcamSizeScale = std::max(0.05f, v);
    else if (key == "cursorSize") params_.cursorSizeScale = std::max(0.0f, v);
    else if (key == "cursorClickBounce") params_.cursorBounceScale = std::max(0.0f, v);
    else if (key == "cursorSmoothing") params_.cursorSmoothing = std::clamp(v, 0.0f, 1.0f);
    else if (key == "cursorMotionBlur") {
        params_.cursorMotionBlur = std::clamp(v, 0.0f, 1.0f);
    }
}

void LiveState::SetParamStr(const std::string& key, const std::string& value) {
    std::lock_guard<std::mutex> lock(mutex_);
    if (key == "backgroundColor") {
        std::array<float, 4> color;
        if (ParseHexColor(value, &color) > 0.0f) params_.bgColor = color;
    } else if (key == "webcamShape") {
        params_.webcamShape = WebcamShapeCode(value);
    }
}

InspectorParams LiveState::Params() const {
    std::lock_guard<std::mutex> lock(mutex_);
    return params_;
}

void LiveState::SetPlaying(bool playing) { playing_.store(playing, std::memory_order_relaxed); }

bool LiveState::Playing() const { return playing_.load(std::memory_order_relaxed); }

void LiveState::SetTime(double seconds) {
    std::lock_guard<std::mutex> lock(mutex_);
    requestedTime_ = std::max(0.0, seconds);
}

std::optional<double> LiveState::TakeRequestedTime() {
    std::lock_guard<std::mutex> lock(mutex_);
    std::optional<double> value = requestedTime_;
    requestedTime_.reset();
    return value;
}

void LiveState::SetSceneJson(const std::string& json) {
    std::lock_guard<std::mutex> lock(mutex_);
    sceneJson_ = json;
    sceneDirty_ = true;
    republish_.store(true, std::memory_order_relaxed);
}

std::optional<std::string> LiveState::TakeSceneIfDirty() {
    std::lock_guard<std::mutex> lock(mutex_);
    if (!sceneDirty_ || !sceneJson_) return std::nullopt;
    sceneDirty_ = false;
    return sceneJson_;
}

std::optional<std::string> LiveState::SceneJson() const {
    std::lock_guard<std::mutex> lock(mutex_);
    return sceneJson_;
}

void LiveState::SetActiveClip(const std::string& screenPath, const std::string& webcamPath,
                              double webcamOffsetSec, uint32_t clipIndex, double sourceTimeSec) {
    std::lock_guard<std::mutex> lock(mutex_);
    activeClip_ = ActiveClipRequest{screenPath, webcamPath, webcamOffsetSec, clipIndex,
                                    std::max(0.0, sourceTimeSec)};
}

std::optional<ActiveClipRequest> LiveState::TakeActiveClip() {
    std::lock_guard<std::mutex> lock(mutex_);
    std::optional<ActiveClipRequest> value = activeClip_;
    activeClip_.reset();
    return value;
}

bool LiveState::ConsumeRepublish() {
    return republish_.exchange(false, std::memory_order_relaxed);
}

void LiveState::SetFatalError(const std::string& message) {
    std::lock_guard<std::mutex> lock(mutex_);
    fatal_ = message;
}

std::optional<std::string> LiveState::FatalError() const {
    std::lock_guard<std::mutex> lock(mutex_);
    return fatal_;
}

} // namespace windowrec
