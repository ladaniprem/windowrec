#pragma once

#include <array>
#include <atomic>
#include <cstdint>
#include <mutex>
#include <optional>
#include <string>
#include <utility>

#include "live_frames.h"

namespace windowrec {

struct InspectorParams {
    float bgBlur = 0.0f;
    std::array<float, 4> bgColor = {0.10f, 0.11f, 0.14f, 1.0f};
    float shadowScale = 1.0f;
    float radiusScale = 1.0f;
    uint32_t mblurTaps = 8;
    float padding = 0.0f;
    float webcamSizeScale = 1.0f;
    bool webcamMirror = false;
    uint32_t webcamShape = 3;
    bool cursorShow = true;
    float cursorSizeScale = 1.0f;
    float cursorBounceScale = 1.0f;
    float cursorSmoothing = 0.0f;
    float cursorMotionBlur = 0.0f;
    bool cursorModel3d = false;
    bool cursorAutoHide = false;
};

struct ActiveClipRequest {
    std::string screenPath;
    std::string webcamPath;
    double webcamOffsetSec = 0.0;
    uint32_t clipIndex = 0;
    double sourceTimeSec = 0.0;
};

float ParseHexColor(const std::string& text, std::array<float, 4>* out);
uint32_t WebcamShapeCode(const std::string& shape);

// Shared state between the calling thread and the future render thread, plus
// the addon-facing LiveView operations that do not need the GPU.
class LiveState {
public:
    LiveState();

    void SetRect(uint32_t w, uint32_t h);
    std::pair<uint32_t, uint32_t> Rect() const;

    // Frame delivery.
    uint64_t PublishFrame(uint32_t width, uint32_t height,
                          const std::vector<uint8_t>& rgba);
    std::optional<FramePacket> LatestFrame() const;
    std::optional<FramePacket> LatestFrameSince(uint64_t sinceGen) const;
    void ClearFrame();

    // Shared-texture ring delivery.
    bool SetSharedFrames(bool enabled);
    bool SharedFramesEnabled() const;
    bool ClaimSharedSlot(uint32_t slots, uint32_t* outSlot);
    void PublishSharedFrame(const SharedFrame& frame);
    std::optional<SharedFrame> TakeSharedFrame(uint64_t sinceGen);
    void ReleaseSharedFrame(uint32_t slot, uint64_t gen);

    // Inspector parameters.
    void SetParamBool(const std::string& key, bool value);
    void SetParamNum(const std::string& key, double value);
    void SetParamStr(const std::string& key, const std::string& value);
    InspectorParams Params() const;

    // Transport + scene/source requests.
    void SetPlaying(bool playing);
    bool Playing() const;
    void SetTime(double seconds);
    std::optional<double> TakeRequestedTime();
    void SetSceneJson(const std::string& json);
    std::optional<std::string> TakeSceneIfDirty();
    std::optional<std::string> SceneJson() const;
    void SetActiveClip(const std::string& screenPath, const std::string& webcamPath,
                       double webcamOffsetSec, uint32_t clipIndex, double sourceTimeSec);
    std::optional<ActiveClipRequest> TakeActiveClip();

    // Lifecycle + republish flag.
    void RequestStop() { stop_.store(true, std::memory_order_seq_cst); }
    bool StopRequested() const { return stop_.load(std::memory_order_seq_cst); }
    void RequestRepublish() { republish_.store(true, std::memory_order_relaxed); }
    bool ConsumeRepublish();
    void SetFatalError(const std::string& message);
    std::optional<std::string> FatalError() const;
    uint64_t CurrentGen() const { return frameGen_.load(std::memory_order_relaxed); }

private:
    mutable std::mutex mutex_;
    std::pair<uint32_t, uint32_t> previewSize_ = {1, 1};
    InspectorParams params_;
    std::optional<double> requestedTime_;
    std::optional<ActiveClipRequest> activeClip_;
    std::optional<std::string> sceneJson_;
    bool sceneDirty_ = false;
    std::optional<std::string> fatal_;
    FrameStore frameStore_;
    SlotBook slotBook_;
    std::atomic<uint64_t> frameGen_{0};
    std::atomic<bool> sharedFrames_{false};
    std::atomic<bool> playing_{true};
    std::atomic<bool> stop_{false};
    std::atomic<bool> republish_{false};
};

} // namespace windowrec
