#ifndef __STDC_CONSTANT_MACROS
#define __STDC_CONSTANT_MACROS
#endif

#include "cpu_frames.h"

#include <algorithm>
#include <cstring>
#include <stdexcept>
#include <string>

extern "C" {
#include <libavutil/frame.h>
#include <libavutil/pixfmt.h>
#include <libswscale/swscale.h>
}

namespace windowrec {
namespace {

// swscale algorithm flag; POINT because conversion is at equal dimensions.
constexpr int kSwsPoint = 0x10;

void CheckHr(HRESULT hr, const char* what) {
    if (FAILED(hr)) {
        throw std::runtime_error(std::string(what) + " (HRESULT " + std::to_string(hr) + ")");
    }
}

} // namespace

CpuFrames::CpuFrames(const Gpu& gpu) : dev_(gpu.device), ctx_(gpu.context) {
    present_ = av_frame_alloc();
    nv12_ = av_frame_alloc();
    if (!present_ || !nv12_) {
        if (present_) av_frame_free(&present_);
        if (nv12_) av_frame_free(&nv12_);
        throw std::runtime_error("av_frame_alloc (CPU backend)");
    }
}

CpuFrames::~CpuFrames() {
    if (present_) {
        // present holds borrowed pointers only: clear them before freeing so no
        // FFmpeg code believes it owns our texture.
        present_->data[0] = nullptr;
        present_->data[1] = nullptr;
        av_frame_free(&present_);
    }
    if (nv12_) av_frame_free(&nv12_);
    if (sws_) sws_freeContext(sws_);
}

void CpuFrames::EnsureSws(int w, int h, int srcFmt, bool full) {
    if (sws_ && swsW_ == w && swsH_ == h && swsFmt_ == srcFmt && swsFull_ == full) return;
    if (sws_) {
        sws_freeContext(sws_);
        sws_ = nullptr;
    }
    if (full) {
        // The range is set before sws_init_context: it picks the converter, and the
        // yuv420p -> NV12 shortcut copies without looking at it otherwise.
        SwsContext* c = sws_alloc_context();
        if (c) {
            c->src_w = w;
            c->src_h = h;
            c->src_format = srcFmt;
            c->dst_w = w;
            c->dst_h = h;
            c->dst_format = AV_PIX_FMT_NV12;
            c->flags = static_cast<int>(kSwsPoint);
            c->src_range = 1;
            c->dst_range = 0;
            if (sws_init_context(c, nullptr, nullptr) < 0) {
                sws_freeContext(c);
                throw std::runtime_error("sws_init_context full range " + std::to_string(w) + "x" +
                                         std::to_string(h) + " fmt " + std::to_string(srcFmt) +
                                         " -> NV12");
            }
        }
        sws_ = c;
    } else {
        sws_ = sws_getContext(w, h, static_cast<AVPixelFormat>(srcFmt), w, h, AV_PIX_FMT_NV12,
                              kSwsPoint, nullptr, nullptr, nullptr);
    }
    if (!sws_) {
        throw std::runtime_error("sws_getContext " + std::to_string(w) + "x" + std::to_string(h) +
                                 " fmt " + std::to_string(srcFmt) + " -> NV12");
    }
    swsW_ = w;
    swsH_ = h;
    swsFmt_ = srcFmt;
    swsFull_ = full;
}

void CpuFrames::EnsureNv12(int w, int h) {
    if (nv12_->width == w && nv12_->height == h && nv12_->format == AV_PIX_FMT_NV12) return;
    av_frame_unref(nv12_);
    nv12_->width = w;
    nv12_->height = h;
    nv12_->format = AV_PIX_FMT_NV12;
    if (av_frame_get_buffer(nv12_, 32) < 0) {
        throw std::runtime_error("av_frame_get_buffer NV12 " + std::to_string(w) + "x" +
                                 std::to_string(h));
    }
}

void CpuFrames::EnsureTex(int w, int h) {
    const uint32_t dimsW = (static_cast<uint32_t>(w) + 1u) & ~1u;
    const uint32_t dimsH = (static_cast<uint32_t>(h) + 1u) & ~1u;
    if (tex_ && texW_ == dimsW && texH_ == dimsH) return;
    D3D11_TEXTURE2D_DESC desc = {};
    desc.Width = dimsW;
    desc.Height = dimsH;
    desc.MipLevels = 1;
    desc.ArraySize = 1;
    desc.Format = DXGI_FORMAT_NV12;
    desc.SampleDesc.Count = 1;
    desc.SampleDesc.Quality = 0;
    desc.Usage = D3D11_USAGE_DYNAMIC;
    desc.BindFlags = D3D11_BIND_SHADER_RESOURCE;
    desc.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
    desc.MiscFlags = 0;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    CheckHr(dev_->CreateTexture2D(&desc, nullptr, tex.GetAddressOf()), "CreateTexture2D NV12");
    if (!tex) throw std::runtime_error("CreateTexture2D NV12 returned null");
    tex_ = tex;
    texW_ = dimsW;
    texH_ = dimsH;
}

void CpuFrames::Upload(int w, int h) {
    EnsureTex(w, h);
    Microsoft::WRL::ComPtr<ID3D11Resource> resource;
    CheckHr(tex_.As(&resource), "ID3D11Texture2D -> ID3D11Resource");
    D3D11_MAPPED_SUBRESOURCE mapped = {};
    CheckHr(ctx_->Map(resource.Get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped), "Map NV12");

    uint8_t* dst = static_cast<uint8_t*>(mapped.pData);
    const size_t pitch = mapped.RowPitch;
    const size_t texW = texW_;
    const size_t texH = texH_;
    const uint8_t* srcY = nv12_->data[0];
    const uint8_t* srcUv = nv12_->data[1];
    const size_t spY = static_cast<size_t>(nv12_->linesize[0]);
    const size_t spUv = static_cast<size_t>(nv12_->linesize[1]);
    // Only copy what exists on both sides: the texture is rounded to even, and
    // swscale rows are padded to their own SIMD alignment.
    const size_t row = std::min({texW, spY, pitch});
    const size_t srcH = static_cast<size_t>(h);
    for (size_t y = 0; y < std::min(texH, srcH); ++y) {
        std::memcpy(dst + y * pitch, srcY + y * spY, row);
    }
    uint8_t* uvBase = dst + pitch * texH;
    const size_t uvRow = std::min({texW, spUv, pitch});
    const size_t chromaRows = (srcH + 1) / 2;
    for (size_t y = 0; y < std::min(texH / 2, chromaRows); ++y) {
        std::memcpy(uvBase + y * pitch, srcUv + y * spUv, uvRow);
    }
    ctx_->Unmap(resource.Get(), 0);

    // The contract the compositor reads, and nothing more: texture, slice, visible.
    // `data` is not backed by buf[], so av_frame_free never frees the texture; this
    // object owns it through tex_.
    present_->data[0] = reinterpret_cast<uint8_t*>(tex_.Get());
    present_->data[1] = nullptr; // slice 0: this texture is not an array
    present_->width = w;
    present_->height = h;
    present_->format = AV_PIX_FMT_D3D11;
}

AVFrame* CpuFrames::Present(AVFrame* src) {
    const int w = src->width;
    const int h = src->height;
    if (w <= 0 || h <= 0) {
        throw std::runtime_error("decoded frame has no dimensions (" + std::to_string(w) + "x" +
                                 std::to_string(h) + ")");
    }
    const bool full = src->color_range == AVCOL_RANGE_JPEG;
    EnsureSws(w, h, src->format, full);
    EnsureNv12(w, h);

    // Destination NV12 planes are nv12_'s own: swscale writes the right format
    // directly, so 10-bit/4:2:2 etc. work without manual interleaving.
    const uint8_t* const* srcData = reinterpret_cast<const uint8_t* const*>(src->data);
    uint8_t* const* dstData = reinterpret_cast<uint8_t* const*>(nv12_->data);
    const int converted =
        sws_scale(sws_, srcData, src->linesize, 0, h, dstData, nv12_->linesize);
    if (converted <= 0) {
        throw std::runtime_error("sws_scale converted " + std::to_string(converted) + " rows");
    }

    Upload(w, h);
    present_->pts = src->pts;
    present_->best_effort_timestamp = src->best_effort_timestamp;
    return present_;
}

} // namespace windowrec
