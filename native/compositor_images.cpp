#include "compositor_images.h"

#include <algorithm>
#include <cstdio>
#include <stdexcept>
#include <string>
#include <tuple>

namespace windowrec {
namespace {

void CheckHr(HRESULT hr, const char* what) {
    if (FAILED(hr)) {
        throw std::runtime_error(std::string(what) + " (HRESULT " +
                                 std::to_string(static_cast<unsigned>(hr)) + ")");
    }
}

} // namespace

std::optional<std::vector<uint8_t>> DecodeDataUri(const std::string& uri) {
    const std::string prefix = "data:";
    if (uri.rfind(prefix, 0) != 0) return std::nullopt;
    const size_t comma = uri.find(',', prefix.size());
    if (comma == std::string::npos) return std::nullopt;
    if (uri.substr(prefix.size(), comma - prefix.size()).find("base64") == std::string::npos) {
        return std::nullopt;
    }
    const size_t payloadStart = comma + 1;
    std::vector<uint8_t> out;
    out.reserve((uri.size() - payloadStart) / 4 * 3);
    uint32_t acc = 0;
    uint32_t bits = 0;
    for (size_t i = payloadStart; i < uri.size(); ++i) {
        const uint8_t c = static_cast<uint8_t>(uri[i]);
        uint32_t v = 0;
        if (c >= 'A' && c <= 'Z') v = c - 'A';
        else if (c >= 'a' && c <= 'z') v = c - 'a' + 26;
        else if (c >= '0' && c <= '9') v = c - '0' + 52;
        else if (c == '+') v = 62;
        else if (c == '/') v = 63;
        else continue;
        acc = (acc << 6) | v;
        bits += 6;
        if (bits >= 8) {
            bits -= 8;
            out.push_back(static_cast<uint8_t>(acc >> bits));
        }
    }
    return out;
}

Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> RgbaSrv(ID3D11Device* device,
                                                          const uint8_t* pixels, uint32_t width,
                                                          uint32_t height) {
    if (!device || !pixels || width == 0 || height == 0) {
        throw std::runtime_error("RgbaSrv: invalid arguments");
    }
    const size_t expected =
        static_cast<size_t>(width) * static_cast<size_t>(height) * 4;
    if (!pixels) throw std::runtime_error("RgbaSrv: null pixels");
    D3D11_TEXTURE2D_DESC td = {};
    td.Width = width;
    td.Height = height;
    td.MipLevels = 1;
    td.ArraySize = 1;
    td.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    td.SampleDesc.Count = 1;
    td.SampleDesc.Quality = 0;
    td.Usage = D3D11_USAGE_IMMUTABLE;
    td.BindFlags = D3D11_BIND_SHADER_RESOURCE;
    td.CPUAccessFlags = 0;
    td.MiscFlags = 0;
    D3D11_SUBRESOURCE_DATA init = {};
    init.pSysMem = pixels;
    init.SysMemPitch = width * 4;
    init.SysMemSlicePitch = 0;
    (void)expected;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    CheckHr(device->CreateTexture2D(&td, &init, tex.GetAddressOf()), "CreateTexture2D RGBA");
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
    CheckHr(device->CreateShaderResourceView(tex.Get(), nullptr, srv.GetAddressOf()),
            "CreateShaderResourceView RGBA");
    return srv;
}

std::vector<std::string> LruEvictions(
    const std::vector<std::tuple<std::string, uint64_t, uint64_t>>& entries, uint64_t budget,
    uint64_t protectFrom) {
    uint64_t total = 0;
    for (const auto& entry : entries) total += std::get<1>(entry);
    std::vector<std::string> out;
    if (total <= budget) return out;
    std::vector<const std::tuple<std::string, uint64_t, uint64_t>*> candidates;
    for (const auto& entry : entries) {
        if (std::get<2>(entry) < protectFrom) candidates.push_back(&entry);
    }
    std::sort(candidates.begin(), candidates.end(),
              [](const auto* a, const auto* b) { return std::get<2>(*a) < std::get<2>(*b); });
    for (const auto* entry : candidates) {
        if (total <= budget) break;
        total -= std::get<1>(*entry);
        out.push_back(std::get<0>(*entry));
    }
    return out;
}

ImageCache::ImageCache(uint64_t budgetBytes) : budget_(budgetBytes) {}

void ImageCache::BeginFrame() { imgFrameStart_ = imgTick_ + 1; }

bool ImageCache::Contains(const std::string& key) const { return entries_.count(key) != 0; }

void ImageCache::Clear() { entries_.clear(); }

CachedImage ImageCache::GetOrLoad(ID3D11Device* device, const std::string& key,
                                  const std::function<RgbaPixels(const std::string&)>& load) {
    const uint64_t tick = ++imgTick_;
    const auto found = entries_.find(key);
    if (found != entries_.end()) {
        found->second.tick = tick;
        return found->second.image;
    }
    RgbaPixels pixels = load(key);
    CachedImage image;
    image.width = pixels.width;
    image.height = pixels.height;
    image.srv = RgbaSrv(device, pixels.pixels.data(), pixels.width, pixels.height);
    entries_[key] = Entry{image, tick};
    std::vector<std::tuple<std::string, uint64_t, uint64_t>> listing;
    listing.reserve(entries_.size());
    for (const auto& it : entries_) {
        const uint64_t bytes =
            static_cast<uint64_t>(it.second.image.width) * it.second.image.height * 4ull;
        listing.emplace_back(it.first, bytes, it.second.tick);
    }
    for (const std::string& victim : LruEvictions(listing, budget_, imgFrameStart_)) {
        entries_.erase(victim);
    }
    return image;
}

std::optional<CachedImage> FxImageCache::Load(
    ID3D11Device* device, const std::string& path,
    const std::function<RgbaPixels(const std::string&)>& load) {
    const auto found = entries_.find(path);
    if (found != entries_.end()) return found->second;
    std::optional<CachedImage> loaded;
    try {
        RgbaPixels pixels = load(path);
        CachedImage image;
        image.width = pixels.width;
        image.height = pixels.height;
        image.srv = RgbaSrv(device, pixels.pixels.data(), pixels.width, pixels.height);
        loaded = image;
    } catch (const std::exception& error) {
        fprintf(stderr, "[shader-fx] %s: %s\n", path.c_str(), error.what());
        loaded.reset();
    }
    if (entries_.size() >= kFxImageCacheSize) entries_.clear();
    entries_[path] = loaded;
    return loaded;
}

} // namespace windowrec
