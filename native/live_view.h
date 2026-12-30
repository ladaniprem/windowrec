#pragma once

#include <atomic>
#include <cstdint>
#include <string>
#include <thread>

#include "live_state.h"
#include "scene_config.h"

#ifdef WINDOWREC_BRIDGE_FFMPEG
#include <vector>

#include <wrl/client.h>

#include "compositor_images.h"
#include "compositor_webcam.h"
#include "segmentation.h"
#include "compositor_surface.h"
#include "compositor_targets.h"
#include "compositor_state.h"
#include "decoder.h"
#include "d3d_windows.h"
#include "shaders.h"
#endif

namespace windowrec {
#ifdef WINDOWREC_BRIDGE_FFMPEG
class TextRasterizer;
struct TextAnnotationCache;

struct WebcamEffectState {
    SegCapture capture;
    WebcamMask mask;
    std::unique_ptr<Segmenter> segmenter;
    bool attempted = false;
    bool failed = false;
};

struct CursorSpriteResource {
    ID3D11ShaderResourceView* srv = nullptr;
    uint32_t width = 0;
    uint32_t height = 0;
    float hotspot[2] = {0.12f, 0.10f};
};

struct CursorDrawState {
    bool visible = false;
    float x = 0.0f;
    float y = 0.0f;
    float opacity = 1.0f;
    float sizePx = 24.0f;
    float clip[4] = {0.0f, 0.0f, 1.0f, 1.0f};
};

Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> MakeArrowCursorSpriteSrv(
    ID3D11Device* device, uint32_t* width, uint32_t* height, float hotspot[2]);

// Renders screen (+ optional webcam PiP + optional cursor overlay) into `out`
// as tightly packed RGBA8 at size.w x size.h, reusing target/cache resources.
bool RenderComposedRgba(Gpu& gpu, CompositorShaders& shaders, CoreStates& states,
                        Decoder& screen, Decoder* webcam, uint32_t width, uint32_t height,
                        Targets& targets, Nv12SrvCache& cache, ImageCache* imageCache,
                        WebcamEffectState* webcamFx, TextRasterizer* textRasterizer,
                        TextAnnotationCache* textCache, const PreviewLayout& layout,
                        const CursorDrawState& cursor, const CursorSpriteResource& cursorSprite,
                        std::vector<uint8_t>& out);
#endif

// Owns the shared preview state and the background render thread that decodes
// the active screen/webcam clips, composes them with D3D11 and publishes RGBA
// frames into LiveState for readFrame.
class LiveView {
public:
    LiveView(uint32_t width, uint32_t height, const std::string& screenPath,
             const std::string& webcamPath, const std::string& cursorPath);
    ~LiveView();

    LiveView(const LiveView&) = delete;
    LiveView& operator=(const LiveView&) = delete;

    LiveState& State() { return state_; }
    const LiveState& State() const { return state_; }

    void Stop();

private:
    void ThreadMain(std::string screenPath, std::string webcamPath, std::string cursorPath);

    LiveState state_;
    std::thread thread_;
    std::atomic<bool> stopped_{false};
};

} // namespace windowrec
