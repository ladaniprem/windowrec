#pragma once

#include <cstdint>
#include <string>
#include <unordered_map>

#include <d3d11.h>
#include <wrl/client.h>

#include "compositor_draw.h"
#include "text_windows.h"

namespace windowrec {

// FNV-1a over pixel-affecting TextSpec fields (content, family, font size,
// color, background, style flags, alignment, valign, box px).
uint64_t TextSpecCacheKey(const TextSpec& spec);

// Per-annotation text texture cache: annotation id -> (SRV, content key).
struct TextAnnotationCache {
    struct Entry {
        Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
        uint64_t key = 0;
    };
    std::unordered_map<std::string, Entry> entries;

    size_t Size() const { return entries.size(); }
    void Clear() { entries.clear(); }
};

// Draws one text annotation (mode 11 premultiplied RGBA) with entrance/exit
// animation and optional typewriter reveal. Uses the cache when the spec key
// matches, otherwise rasterizes via `rasterizer` (optional; missing/failed
// rasterization skips the annotation). Whitespace-only content or reveal <= 0
// skips. Returns true when a layer was drawn.
bool DrawTextAnnotation(ComposePass& pass, TextRasterizer* rasterizer, ID3D11Device* device,
                        TextAnnotationCache& cache, const std::string& annotationId,
                        const TextSpec& spec, const float dst[4], const float quadPx[2],
                        float renderW, float renderH, const std::string& animation,
                        float elapsedMs, float regionMs);

} // namespace windowrec
