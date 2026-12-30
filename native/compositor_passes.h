#pragma once

#include <cstdint>
#include <utility>

#include "compositor_draw.h"
#include "compositor_targets.h"

#include <d3d11.h>
#include <wrl/client.h>

namespace windowrec {

// DOF pyramid levels: min(5, bit width of max(w, h, 1)).
int DofPyramidLevels(uint32_t w, uint32_t h);

// Size of the footage() copy at texture resolution: content cut (in its
// texture's UV) scaled by texture pixels, rounded and clamped to 1..4096.
std::pair<uint32_t, uint32_t> FootageCopyPx(const float contentCut[4], float texW, float texH);

// Fills the half-resolution DOF pyramid from the screen NV12 SRVs: recreates the
// cached target (mip count = DofPyramidLevels) when its size changes, binds the
// main compose state, unbinds t5, clears, draws one mode-0 full-UV pass, rebinds
// compose state, generates mips, and returns the pyramid SRV.
ID3D11ShaderResourceView* FillDofPyramid(ComposePass& pass, RgbaTarget& cache,
                                         ID3D11ShaderResourceView* sy,
                                         ID3D11ShaderResourceView* suv, uint32_t texW,
                                         uint32_t texH);

// Paints the recording at its resolution for footage(): cached RGBA target at
// FootageCopyPx(cut, tex), unbinds t4, clears, draws mode-0 with src=cut,
// rebinds compose state, returns the copy SRV.
ID3D11ShaderResourceView* FillFootageCopy(ComposePass& pass, RgbaTarget& cache,
                                          ID3D11ShaderResourceView* sy,
                                          ID3D11ShaderResourceView* suv, const float cut[4],
                                          uint32_t texW, uint32_t texH);

} // namespace windowrec
