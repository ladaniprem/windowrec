#pragma once

#include <cstdint>

#include <d3d11.h>
#include <wrl/client.h>

#include "d3d_windows.h"

struct AVFrame;
struct SwsContext;

namespace windowrec {

// Decoding axis of the CPU backend: a libavcodec system-memory frame is converted
// to NV12 through swscale, uploaded into a dynamic D3D11 NV12 texture, and
// exposed as an AV_PIX_FMT_D3D11 presentation frame carrying `data[0]` = texture
// pointer, `data[1]` = slice 0/empty, and the visible width/height.
class CpuFrames {
public:
    explicit CpuFrames(const Gpu& gpu);
    ~CpuFrames();
    CpuFrames(const CpuFrames&) = delete;
    CpuFrames& operator=(const CpuFrames&) = delete;

    // Converts `src`, uploads it, and returns the reusable presentation frame
    // (valid until the next Present call). Throws std::runtime_error on failure.
    AVFrame* Present(AVFrame* src);

    // The presentation frame container (never null).
    AVFrame* Current() const { return present_; }

    // The NV12 texture currently backing the presentation frame (may be null
    // before the first Present).
    ID3D11Texture2D* Texture() const { return tex_.Get(); }
    uint32_t TextureWidth() const { return texW_; }
    uint32_t TextureHeight() const { return texH_; }

private:
    void EnsureSws(int w, int h, int srcFmt, bool full);
    void EnsureNv12(int w, int h);
    void EnsureTex(int w, int h);
    void Upload(int w, int h);

    Microsoft::WRL::ComPtr<ID3D11Device> dev_;
    Microsoft::WRL::ComPtr<ID3D11DeviceContext> ctx_;
    SwsContext* sws_ = nullptr;
    int swsW_ = 0;
    int swsH_ = 0;
    int swsFmt_ = -1;
    bool swsFull_ = false;
    AVFrame* nv12_ = nullptr;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex_;
    uint32_t texW_ = 0;
    uint32_t texH_ = 0;
    AVFrame* present_ = nullptr;
};

} // namespace windowrec
