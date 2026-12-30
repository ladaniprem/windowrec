#pragma once

#include <cstddef>
#include <cstdint>
#include <vector>

#include <d3d11.h>
#include <wrl/client.h>

#include "compositor_draw.h"
#include "compositor_surface.h"

namespace windowrec {

// Capture target + CPU staging for extracting the webcam frame that feeds the
// segmentation model, sized to the model input (256x144).
struct SegCapture {
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> rtv;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> rt;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> staging;
    uint32_t width = 0;
    uint32_t height = 0;
};

// Renders the webcam NV12 source (cropped by src UV) at width x height into the
// cached capture target, readbacks RGBA and converts to RGB8 in `out`. Restores
// nothing: call before begin()/compose. Throws std::runtime_error on failure.
void CaptureWebcamRgb(ComposePass& pass, SegCapture& cache, ID3D11ShaderResourceView* wy,
                      ID3D11ShaderResourceView* wuv, const float src[4], uint32_t width,
                      uint32_t height, std::vector<uint8_t>& out);

// Webcam subject mask: R8 dynamic texture + SRV at model resolution, recreated
// only when dimensions change. Written from the inference thread under the
// device's multithread protection.
struct WebcamMask {
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
    uint32_t width = 0;
    uint32_t height = 0;

    bool valid() const { return srv != nullptr && width > 0 && height > 0; }
};

// Uploads `data` (width*height bytes, 0 = background) into the mask texture with
// per-row pitch copy. Throws std::runtime_error if dimensions or length are bad.
void SetWebcamMask(ID3D11Device* device, ID3D11DeviceContext* ctx, WebcamMask& mask,
                   const uint8_t* data, size_t size, uint32_t width, uint32_t height);

// Turns the effect off (the webcam draws unsegmented next frame).
inline void ClearWebcamMask(WebcamMask& mask) { mask = WebcamMask{}; }

// Deterministic flag state (export: synchronous per-frame inference; preview:
// clock-paced worker). Mode switch drops the engine and pending inbox so the next
// frame reinstalls the matching engine.
struct SegmentationMode {
    bool deterministic = false;
    bool failed = false;
};

} // namespace windowrec
