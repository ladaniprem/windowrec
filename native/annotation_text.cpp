#include "annotation_text.h"

#include <algorithm>
#include <cmath>
#include <cstdio>
#include <cstring>

#include "text_anim.h"

namespace windowrec {
namespace {

bool IsBlank(const std::string& s) {
    for (unsigned char c : s) {
        if (c != ' ' && c != '\t' && c != '\r' && c != '\n' && c != '\f' && c != '\v') return false;
    }
    return true;
}

void MixBytes(uint64_t& h, const void* data, size_t size) {
    const auto* bytes = static_cast<const uint8_t*>(data);
    for (size_t i = 0; i < size; ++i) {
        h ^= static_cast<uint64_t>(bytes[i]);
        h *= 0x100000001b3ull;
    }
}

void MixString(uint64_t& h, const std::string& s) { MixBytes(h, s.data(), s.size()); }

void MixF32(uint64_t& h, float v) {
    uint32_t bits = 0;
    std::memcpy(&bits, &v, sizeof(bits));
    // Little-endian byte order, matching the cache-key contract.
    const uint8_t b[4] = {static_cast<uint8_t>(bits & 0xFF), static_cast<uint8_t>((bits >> 8) & 0xFF),
                          static_cast<uint8_t>((bits >> 16) & 0xFF),
                          static_cast<uint8_t>((bits >> 24) & 0xFF)};
    MixBytes(h, b, 4);
}

} // namespace

uint64_t TextSpecCacheKey(const TextSpec& s) {
    uint64_t h = 0xcbf29ce484222325ull;
    MixString(h, s.content);
    MixString(h, s.fontFamily);
    MixF32(h, s.fontSizePx);
    for (float c : s.color) MixF32(h, c);
    for (float c : s.background) MixF32(h, c);
    const uint8_t flags[3] = {static_cast<uint8_t>(s.bold ? 1 : 0),
                              static_cast<uint8_t>(s.italic ? 1 : 0),
                              static_cast<uint8_t>(s.underline ? 1 : 0)};
    MixBytes(h, flags, 3);
    MixString(h, s.align);
    MixString(h, s.valign);
    const uint8_t box[8] = {static_cast<uint8_t>(s.boxPx[0] & 0xFF),
                            static_cast<uint8_t>((s.boxPx[0] >> 8) & 0xFF),
                            static_cast<uint8_t>((s.boxPx[0] >> 16) & 0xFF),
                            static_cast<uint8_t>((s.boxPx[0] >> 24) & 0xFF),
                            static_cast<uint8_t>(s.boxPx[1] & 0xFF),
                            static_cast<uint8_t>((s.boxPx[1] >> 8) & 0xFF),
                            static_cast<uint8_t>((s.boxPx[1] >> 16) & 0xFF),
                            static_cast<uint8_t>((s.boxPx[1] >> 24) & 0xFF)};
    MixBytes(h, box, 8);
    return h;
}

bool DrawTextAnnotation(ComposePass& pass, TextRasterizer* rasterizer, ID3D11Device* device,
                        TextAnnotationCache& cache, const std::string& annotationId,
                        const TextSpec& spec, const float dst[4], const float quadPx[2],
                        float renderW, float renderH, const std::string& animation,
                        float elapsedMs, float regionMs) {
    (void)quadPx;
    if (IsBlank(spec.content)) return false;
    const uint64_t key = TextSpecCacheKey(spec);
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
    const auto found = cache.entries.find(annotationId);
    if (found != cache.entries.end() && found->second.key == key) {
        srv = found->second.srv;
    } else if (rasterizer && device) {
        try {
            srv = rasterizer->Rasterize(device, spec);
            cache.entries[annotationId] = TextAnnotationCache::Entry{srv, key};
        } catch (const std::exception& e) {
            fprintf(stderr, "[text annotation] %s: %s\n", annotationId.c_str(), e.what());
            return false;
        }
    }
    if (!srv) return false;

    const TextAnimationState anim = TextAnimation(animation, elapsedMs, regionMs);
    const float animPx = renderH / kAnimationReferenceHeight;
    float ax = dst[0] + anim.translateX * animPx / renderW;
    float ay = dst[1] + anim.translateY * animPx / renderH;
    float aw = dst[2];
    float ah = dst[3];
    if (std::fabs(anim.scale - 1.0f) > 1e-4f) {
        const float cx = ax + aw * 0.5f;
        const float cy = ay + ah * 0.5f;
        aw *= anim.scale;
        ah *= anim.scale;
        ax = cx - aw * 0.5f;
        ay = cy - ah * 0.5f;
    }
    const float reveal = std::clamp(anim.reveal, 0.0f, 1.0f);
    if (reveal <= 0.0f) return false;
    const bool isRtl = IsRtlText(spec.content);
    float revealDst[4], revealSrc[4];
    RevealQuad(ax, ay, aw, ah, reveal, isRtl, revealDst, revealSrc);
    ID3D11ShaderResourceView* srvs[1] = {srv.Get()};
    pass.ctx->PSSetShaderResources(2, 1, srvs);
    LayerCB cb = {};
    std::memcpy(cb.dst, revealDst, sizeof(cb.dst));
    std::memcpy(cb.src, revealSrc, sizeof(cb.src));
    cb.quadPx[0] = revealDst[2] * renderW;
    cb.quadPx[1] = ah * renderH;
    cb.mode = 11.0f;
    cb.color[0] = 1.0f;
    cb.color[1] = 1.0f;
    cb.color[2] = 1.0f;
    cb.color[3] = anim.opacity;
    DrawSolid(pass, cb);
    return true;
}

} // namespace windowrec
