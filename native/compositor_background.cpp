#include "compositor_background.h"

#include <algorithm>
#include <array>
#include <cctype>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <limits>
#include <stdexcept>
#include <string>

#include "compositor_layers.h"

namespace windowrec {
namespace {

std::string Trim(const std::string& s) {
    size_t a = 0;
    while (a < s.size() && std::isspace(static_cast<unsigned char>(s[a]))) ++a;
    size_t b = s.size();
    while (b > a && std::isspace(static_cast<unsigned char>(s[b - 1]))) --b;
    return s.substr(a, b - a);
}

std::string Lower(std::string s) {
    for (char& c : s) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return s;
}

bool StripColorFn(const std::string& s, const std::string& name, std::string* inner) {
    if (s.size() < name.size() || Lower(s.substr(0, name.size())) != name) return false;
    const std::string after = s.substr(name.size());
    if (after.size() < 2 || after.front() != '(' || after.back() != ')') return false;
    const std::string trimmed = Trim(after.substr(1, after.size() - 2));
    if (trimmed.empty()) return false;
    *inner = trimmed;
    return true;
}

bool ParseChannel(const std::string& raw, float maxValue, float* out) {
    const std::string t = Trim(raw);
    if (t.empty()) return false;
    char* end = nullptr;
    const double v = std::strtod(t.c_str(), &end);
    if (end == t.c_str() || *end != '\0') return false;
    if (!std::isfinite(v) || v < 0.0 || v > maxValue) return false;
    *out = static_cast<float>(v / maxValue);
    return true;
}

bool ParseRGBComponents(const std::string& s, float out[4]) {
    std::vector<std::string> parts;
    size_t start = 0;
    while (true) {
        const size_t comma = s.find(',', start);
        if (comma == std::string::npos) {
            parts.push_back(Trim(s.substr(start)));
            break;
        }
        parts.push_back(Trim(s.substr(start, comma - start)));
        start = comma + 1;
    }
    float alpha = 1.0f;
    if (parts.size() == 4) {
        if (!ParseChannel(parts[3], 1.0f, &alpha)) return false;
    } else if (parts.size() != 3) {
        return false;
    }
    for (int i = 0; i < 3; ++i) {
        if (!ParseChannel(parts[i], 255.0f, &out[i])) return false;
    }
    out[3] = alpha;
    return true;
}

int HexDigit(char c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

float GradientMiss(const std::vector<std::array<float, 4>>& knots, size_t i) {
    const auto& p = knots[i - 1];
    const auto& k = knots[i];
    const auto& n = knots[i + 1];
    const float span = n[3] - p[3];
    if (span <= 1e-6f) return 0.0f;
    const float f = (k[3] - p[3]) / span;
    float sum = 0.0f;
    for (int c = 0; c < 3; ++c) {
        sum += std::fabs(k[c] - (p[c] + (n[c] - p[c]) * f));
    }
    return sum;
}

void DrawSolidColor(ComposePass& pass, const float color[4], const float dst[4],
                    const float quadPx[2], float radiusPx) {
    LayerCB cb = {};
    std::memcpy(cb.dst, dst, sizeof(cb.dst));
    cb.quadPx[0] = quadPx[0];
    cb.quadPx[1] = quadPx[1];
    cb.radiusPx = radiusPx;
    cb.mode = 1.0f;
    std::memcpy(cb.color, color, sizeof(cb.color));
    DrawSolid(pass, cb);
}

} // namespace

bool ParseHex(const std::string& s, float out[4]) {
    const std::string trimmed = Trim(s);
    if (Lower(trimmed) == "transparent") {
        out[0] = out[1] = out[2] = out[3] = 0.0f;
        return true;
    }
    std::string inner;
    if (StripColorFn(trimmed, "rgba", &inner)) return ParseRGBComponents(inner, out);
    if (StripColorFn(trimmed, "rgb", &inner)) return ParseRGBComponents(inner, out);
    size_t hStart = 0;
    while (hStart < trimmed.size() && trimmed[hStart] == '#') ++hStart;
    const std::string h = trimmed.substr(hStart);
    for (unsigned char c : h) {
        if (c >= 0x80 || HexDigit(static_cast<char>(c)) < 0) return false;
    }
    int r, g, b;
    if (h.size() == 3) {
        r = HexDigit(h[0]) * 17;
        g = HexDigit(h[1]) * 17;
        b = HexDigit(h[2]) * 17;
    } else if (h.size() == 6) {
        r = HexDigit(h[0]) * 16 + HexDigit(h[1]);
        g = HexDigit(h[2]) * 16 + HexDigit(h[3]);
        b = HexDigit(h[4]) * 16 + HexDigit(h[5]);
    } else {
        return false;
    }
    out[0] = static_cast<float>(r) / 255.0f;
    out[1] = static_cast<float>(g) / 255.0f;
    out[2] = static_cast<float>(b) / 255.0f;
    out[3] = 1.0f;
    return true;
}

void WallpaperMotionSlots(WallpaperMotion motion, float programmeT, float aspect,
                          float outAnim[2], float outMb[4]) {
    float index = 0.0f;
    if (motion == WallpaperMotion::None) {
        outAnim[0] = outAnim[1] = 0.0f;
        outMb[0] = outMb[1] = outMb[2] = outMb[3] = 0.0f;
        return;
    } else if (motion == WallpaperMotion::Drift) {
        index = 1.0f;
    } else if (motion == WallpaperMotion::Aurora) {
        index = 2.0f;
    } else if (motion == WallpaperMotion::Waves) {
        index = 3.0f;
    } else {
        outAnim[0] = outAnim[1] = 0.0f;
        outMb[0] = outMb[1] = outMb[2] = outMb[3] = 0.0f;
        return;
    }
    float wrapped = std::fmod(programmeT, kWallpaperMotionPeriodS);
    if (wrapped < 0.0f) wrapped += kWallpaperMotionPeriodS;
    outAnim[0] = wrapped;
    outAnim[1] = index;
    outMb[0] = aspect;
    outMb[1] = outMb[2] = outMb[3] = 0.0f;
}

LayerCB GradientLayer(const std::vector<std::string>& stops, const std::vector<float>& offsets,
                      const float fallback[4]) {
    std::vector<std::array<float, 4>> knots;
    float floor = 0.0f;
    for (size_t i = 0; i < stops.size(); ++i) {
        float c[4];
        if (!ParseHex(stops[i], c)) continue;
        float raw = 0.0f;
        if (offsets.size() == stops.size()) {
            raw = offsets[i];
        } else if (stops.size() > 1) {
            raw = static_cast<float>(i) / static_cast<float>(stops.size() - 1);
        }
        float at = floor;
        if (std::isfinite(raw)) at = std::clamp(raw, 0.0f, 1.0f);
        if (at < floor) at = floor;
        floor = at;
        // Translucent stops are premultiplied: the background below is opaque.
        knots.push_back({c[0] * c[3], c[1] * c[3], c[2] * c[3], at});
    }
    if (knots.empty()) knots.push_back({fallback[0], fallback[1], fallback[2], 0.0f});
    while (knots.size() > 4) {
        size_t best = 1;
        float bestMiss = std::numeric_limits<float>::infinity();
        for (size_t i = 1; i < knots.size() - 1; ++i) {
            const float miss = GradientMiss(knots, i);
            if (miss < bestMiss) {
                best = i;
                bestMiss = miss;
            }
        }
        knots.erase(knots.begin() + static_cast<std::ptrdiff_t>(best));
    }
    while (knots.size() < 4) knots.push_back(knots.back());
    LayerCB cb = {};
    cb.mode = 5.0f;
    std::memcpy(cb.color, knots[0].data(), sizeof(cb.color));
    std::memcpy(cb.srcPrev, knots[1].data(), sizeof(cb.srcPrev));
    std::memcpy(cb.dstPrev, knots[2].data(), sizeof(cb.dstPrev));
    std::memcpy(cb.src, knots[3].data(), sizeof(cb.src));
    return cb;
}

void DrawWebcamBackground(ComposePass& pass, const Background* bg, const float dst[4],
                          const float quadPx[2], float radiusPx, ID3D11Device* device,
                          ImageCache* imageCache,
                          const std::function<RgbaPixels(const std::string&)>& loadImage) {
    const float black[4] = {0.0f, 0.0f, 0.0f, 1.0f};
    if (!bg || bg->kind == BackgroundKind::None) {
        DrawSolidColor(pass, black, dst, quadPx, radiusPx);
        return;
    }
    if (bg->kind == BackgroundKind::Color) {
        float color[4];
        DrawSolidColor(pass, ParseHex(bg->color, color) ? color : black, dst, quadPx, radiusPx);
        return;
    }
    if (bg->kind == BackgroundKind::Gradient) {
        const float angle = bg->angleDeg * 3.14159265358979323846f / 180.0f;
        const float dir[2] = {std::sin(angle), -std::cos(angle)};
        LayerCB cb = GradientLayer(bg->stops, bg->offsets, black);
        std::memcpy(cb.dst, dst, sizeof(cb.dst));
        cb.quadPx[0] = quadPx[0];
        cb.quadPx[1] = quadPx[1];
        cb.radiusPx = radiusPx;
        cb.fx[0] = dir[0];
        cb.fx[1] = dir[1];
        // Bubble gradients stay still regardless of wallpaper motion.
        DrawSolid(pass, cb);
        return;
    }
    if (bg->kind == BackgroundKind::Image) {
        const float aspect = quadPx[1] > 0.0f ? quadPx[0] / quadPx[1] : 1.0f;
        try {
            if (!device || !imageCache || !loadImage) {
                throw std::runtime_error("image cache unavailable");
            }
            CachedImage image = imageCache->GetOrLoad(device, bg->imagePath, loadImage);
            const float anim[2] = {0.0f, 0.0f};
            const float mb[4] = {0.0f, 0.0f, 0.0f, 0.0f};
            DrawImageIn(pass, image.srv.Get(), image.width, image.height, dst, quadPx, radiusPx,
                        aspect, anim, mb);
        } catch (const std::exception& e) {
            fprintf(stderr, "[compositor] webcam background \"%s\": %s\n", bg->imagePath.c_str(),
                    e.what());
            DrawSolidColor(pass, black, dst, quadPx, radiusPx);
        }
        return;
    }
    DrawSolidColor(pass, black, dst, quadPx, radiusPx);
}

} // namespace windowrec
