#pragma once

#include <cstdint>
#include <string>

#include "compositor_draw.h"
#include "compositor_surface.h"

namespace windowrec {

// Blits the composed RT (ps_tex/sampler) into an external RTV scaled into the
// viewport (x,y,w,h) in pixels (preview backbuffer). Caller clears letterbox.
void BlitTo(ComposePass& pass, ID3D11RenderTargetView* rtv, ID3D11ShaderResourceView* rtSrv,
            float x, float y, float w, float h);

// Debug: writes tightly packed RGBA8 bytes of the composed RT to `path`.
// Returns bytes written; throws std::runtime_error on failure.
size_t DumpRaw(ComposePass& pass, ID3D11Texture2D* rtTex, ID3D11Texture2D* stagingTex,
               uint32_t renderW, uint32_t renderH, const std::string& path);

// Debug: writes our NV12 texture as raw Y (full height) then UV (half height) to
// `path`. Returns bytes written; throws on failure.
size_t DumpNv12(ComposePass& pass, ID3D11Texture2D* nv12Tex, uint32_t renderW,
                uint32_t renderH, const std::string& path);

// Drops cached decoder SRV copies and full-range tags (after a decoder set closes).
inline void ClearSrvCache(Nv12SrvCache& cache) { cache.Clear(); }

} // namespace windowrec
