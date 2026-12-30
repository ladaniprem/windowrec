#pragma once

#include <cstdint>
#include <functional>
#include <optional>
#include <string>
#include <unordered_map>
#include <vector>

#include <d3d11.h>
#include <wrl/client.h>

namespace windowrec {

constexpr uint64_t kImgCacheBudgetBytes = 512ull * 1024ull * 1024ull;
constexpr size_t kFxImageCacheSize = 16;

struct RgbaPixels {
    uint32_t width = 0;
    uint32_t height = 0;
    std::vector<uint8_t> pixels; // RGBA8, width * height * 4
};

struct CachedImage {
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
    uint32_t width = 0;
    uint32_t height = 0;
};

// Decodes a base64 `data:...;base64,....` URI (ignoring invalid chars/padding);
// nullopt when it is not such a URI.
std::optional<std::vector<uint8_t>> DecodeDataUri(const std::string& uri);

// Uploads RGBA8 pixels into an immutable R8G8B8A8_UNORM texture and returns its
// SRV. Throws std::runtime_error on D3D failure or mismatched pixel count.
Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> RgbaSrv(ID3D11Device* device,
                                                          const uint8_t* pixels, uint32_t width,
                                                          uint32_t height);

// LRU eviction policy shared by texture caches: entries are (key, bytes, last
// use tick), evicted oldest-first until total <= budget, never touching entries
// whose tick >= protectFrom (anything used since the current frame began). Stops
// above budget if only protected entries remain.
std::vector<std::string> LruEvictions(
    const std::vector<std::tuple<std::string, uint64_t, uint64_t>>& entries, uint64_t budget,
    uint64_t protectFrom);

// Wallpaper/annotation image cache with a loader hook (file or data-URI decode
// stays platform-side). Ticks bump on every touch; BeginFrame protects all
// entries touched during this frame from LRU eviction.
class ImageCache {
public:
    explicit ImageCache(uint64_t budgetBytes = kImgCacheBudgetBytes);

    void BeginFrame();
    // Returns cached entry for `key`, or calls `load` and uploads `RgbaSrv`.
    // Throws std::runtime_error when loading fails. Evicts LRU entries beyond
    // budget after inserting, protecting this frame's active set.
    CachedImage GetOrLoad(ID3D11Device* device, const std::string& key,
                          const std::function<RgbaPixels(const std::string&)>& load);

    bool Contains(const std::string& key) const;
    size_t Size() const { return entries_.size(); }
    void Clear();

private:
    struct Entry {
        CachedImage image;
        uint64_t tick = 0;
    };

    uint64_t budget_;
    uint64_t imgTick_ = 0;
    uint64_t imgFrameStart_ = 0;
    std::unordered_map<std::string, Entry> entries_;
};

// Shader-effect image cache (`image()`): keyed by path, cleared wholesale once it
// reaches kFxImageCacheSize. Failed loads are cached as nullopt so the effect
// reads transparent and the file is not retried every frame.
class FxImageCache {
public:
    std::optional<CachedImage> Load(ID3D11Device* device, const std::string& path,
                                    const std::function<RgbaPixels(const std::string&)>& load);
    size_t Size() const { return entries_.size(); }
    void Clear() { entries_.clear(); }

private:
    std::unordered_map<std::string, std::optional<CachedImage>> entries_;
};

} // namespace windowrec
