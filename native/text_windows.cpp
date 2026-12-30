#include <windows.h>

#include "text_windows.h"

#include <algorithm>
#include <cctype>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <filesystem>
#include <stdexcept>
#include <vector>

namespace windowrec {
namespace {

void CheckHr(HRESULT hr, const char* what) {
    if (FAILED(hr)) {
        char buf[96];
        _snprintf_s(buf, sizeof(buf), _TRUNCATE, "%s (HRESULT 0x%08X)", what,
                    static_cast<unsigned>(hr));
        throw std::runtime_error(buf);
    }
}

std::wstring ToWide(const std::string& utf8) {
    if (utf8.empty()) return std::wstring();
    int n = MultiByteToWideChar(CP_UTF8, 0, utf8.data(), static_cast<int>(utf8.size()), nullptr, 0);
    std::wstring out(n, L'\0');
    MultiByteToWideChar(CP_UTF8, 0, utf8.data(), static_cast<int>(utf8.size()), out.data(), n);
    return out;
}

std::vector<std::filesystem::path> FontFilesIn(const std::filesystem::path& dir) {
    std::vector<std::filesystem::path> files;
    std::error_code ec;
    if (!std::filesystem::exists(dir, ec) || ec) return files;
    for (std::filesystem::directory_iterator it(dir, ec), end; it != end && !ec; it.increment(ec)) {
        if (!it->is_regular_file(ec)) continue;
        std::string ext = it->path().extension().string();
        std::transform(ext.begin(), ext.end(), ext.begin(),
                       [](unsigned char c) { return static_cast<char>(std::tolower(c)); });
        if (ext == ".ttf" || ext == ".otf") files.push_back(it->path());
    }
    std::sort(files.begin(), files.end());
    return files;
}

std::vector<std::filesystem::path> EmbeddedFontFiles() {
    const char* dir = std::getenv("WINDOWREC_FONTS_DIR");
    if (!dir || !*dir) return {};
    return FontFilesIn(std::filesystem::path(dir));
}

Microsoft::WRL::ComPtr<IDWriteFontCollection1> PrivateFontCollection(
    IDWriteFactory* dwrite, const std::vector<std::filesystem::path>& files) {
    if (files.empty()) return nullptr;
    Microsoft::WRL::ComPtr<IDWriteFactory5> factory5;
    CheckHr(dwrite->QueryInterface(IID_PPV_ARGS(&factory5)), "IDWriteFactory5");
    Microsoft::WRL::ComPtr<IDWriteFontSetBuilder1> builder;
    CheckHr(factory5->CreateFontSetBuilder(builder.GetAddressOf()), "CreateFontSetBuilder");
    for (const auto& path : files) {
        Microsoft::WRL::ComPtr<IDWriteFontFile> file;
        const std::wstring widePath = path.wstring();
        CheckHr(factory5->CreateFontFileReference(widePath.c_str(), nullptr, &file),
                "CreateFontFileReference");
        CheckHr(builder->AddFontFile(file.Get()), "AddFontFile");
    }
    Microsoft::WRL::ComPtr<IDWriteFontSet> fontSet;
    CheckHr(builder->CreateFontSet(fontSet.GetAddressOf()), "CreateFontSet");
    Microsoft::WRL::ComPtr<IDWriteFontCollection1> collection;
    CheckHr(factory5->CreateFontCollectionFromFontSet(fontSet.Get(), collection.GetAddressOf()),
            "CreateFontCollectionFromFontSet");
    return collection;
}

// First-strong-character direction (UAX #9 P2/P3), matching textanim.IsRTLText.
bool IsRTLText(const std::wstring& text) {
    auto strongRTL = [](uint32_t r) {
        if ((r >= 0x0660 && r <= 0x0669) || (r >= 0x06F0 && r <= 0x06F9)) return false;
        return (r >= 0x0590 && r <= 0x05FF) || // Hebrew
               (r >= 0x0600 && r <= 0x06FF) || // Arabic
               (r >= 0x0700 && r <= 0x074F) || // Syriac
               (r >= 0x0780 && r <= 0x07BF) || // Thaana
               (r >= 0x07C0 && r <= 0x07FF) || // NKo
               (r >= 0x1E900 && r <= 0x1E95F);  // Adlam
    };
    auto skipped = [](uint32_t r) {
        return r == 0xFEFF || (r >= 0x200B && r <= 0x200F) || (r >= 0x202A && r <= 0x202E) ||
               (r >= 0x2060 && r <= 0x206F);
    };
    for (size_t i = 0; i < text.size(); ++i) {
        uint32_t r = text[i];
        if (r == 0x2066 || r == 0x2067 || r == 0x2068) {
            int depth = 1;
            while (++i < text.size() && depth > 0) {
                if (text[i] == 0x2066 || text[i] == 0x2067 || text[i] == 0x2068) ++depth;
                else if (text[i] == 0x2069) --depth;
            }
            continue;
        }
        if (skipped(r)) continue;
        if (strongRTL(r)) return true;
        // ASCII letter is L; other letters approximate as L. Digits are neutral.
        if (r >= '0' && r <= '9') continue;
        if ((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')) return false;
        if (r >= 0x00C0 && !(r >= 0x2000 && r <= 0x2BFF)) return false;
    }
    return false;
}

void ConfigureHorizontalLayout(IDWriteTextFormat* format, const std::wstring& content,
                              const std::string& align) {
    const bool rtl = IsRTLText(content);
    CheckHr(format->SetReadingDirection(rtl ? DWRITE_READING_DIRECTION_RIGHT_TO_LEFT
                                            : DWRITE_READING_DIRECTION_LEFT_TO_RIGHT),
            "SetReadingDirection");
    DWRITE_TEXT_ALIGNMENT a = DWRITE_TEXT_ALIGNMENT_CENTER;
    if ((align == "left" && !rtl) || (align == "right" && rtl)) {
        a = DWRITE_TEXT_ALIGNMENT_LEADING;
    } else if ((align == "right" && !rtl) || (align == "left" && rtl)) {
        a = DWRITE_TEXT_ALIGNMENT_TRAILING;
    }
    CheckHr(format->SetTextAlignment(a), "SetTextAlignment");
}

D2D1_RECT_F PlateRect(const DWRITE_TEXT_METRICS& m, float boxW, float boxH, float padX, float padY) {
    const float left = std::max(m.left, 0.0f);
    const float top = std::max(m.top, 0.0f);
    const float right = std::min(m.left + m.width + padX * 2.0f, boxW);
    const float bottom = std::min(m.top + m.height + padY * 2.0f, boxH);
    D2D1_RECT_F rect = {};
    rect.left = left;
    rect.top = top;
    rect.right = right;
    rect.bottom = bottom;
    return rect;
}

} // namespace

float TextPlatePadX(float fontPx) { return std::max(fontPx, 1.0f) * 0.2f; }
float TextPlatePadY(float fontPx) { return std::max(fontPx, 1.0f) * 0.1f; }

float TextPlateRadius(float fontPx, float plateW, float plateH) {
    float r = std::max(fontPx, 1.0f) * (4.0f / 48.0f);
    r = std::min(r, plateW * 0.5f);
    r = std::min(r, plateH * 0.5f);
    return std::max(r, 0.0f);
}

float TextLayoutWidth(float boxW, float fontPx) {
    return std::max(boxW - TextPlatePadX(fontPx) * 2.0f, 1.0f);
}

TextRasterizer::TextRasterizer() {
    // SINGLE_THREADED: the compositor renders on one thread; multithreaded mode
    // adds a lock per call for nothing.
    CheckHr(D2D1CreateFactory(D2D1_FACTORY_TYPE_SINGLE_THREADED, __uuidof(ID2D1Factory), nullptr,
                              reinterpret_cast<void**>(d2d_.GetAddressOf())),
            "D2D1CreateFactory");
    CheckHr(DWriteCreateFactory(DWRITE_FACTORY_TYPE_SHARED, __uuidof(IDWriteFactory),
                                reinterpret_cast<IUnknown**>(dwrite_.GetAddressOf())),
            "DWriteCreateFactory");
    try {
        fonts_ = PrivateFontCollection(dwrite_.Get(), EmbeddedFontFiles());
    } catch (const std::exception& e) {
        fprintf(stderr, "[text] bundled fonts not loaded (%s): using system fonts\n", e.what());
        fonts_.Reset();
    }
}

Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> TextRasterizer::Rasterize(
    ID3D11Device* device, const TextSpec& spec) const {
    if (spec.content.empty()) throw std::runtime_error("empty text");
    // Supersample small text so the preview (which renders at the on-screen frame size, often
    // a third of 1080p) is rasterized at a legible size and filtered down, instead of drawing
    // DirectWrite at ~11 px and looking blurry. At 1080p export size the scale is 1 and nothing
    // changes.
    const float baseFontPx = std::max(spec.fontSizePx, 1.0f);
    const float ssFloat = std::clamp(std::ceil(28.0f / baseFontPx), 1.0f, 4.0f);
    const uint32_t ss = static_cast<uint32_t>(ssFloat + 0.5f);
    const uint32_t w = std::max(spec.boxPx[0] * ss, 1u);
    const uint32_t h = std::max(spec.boxPx[1] * ss, 1u);

    // B8G8R8A8 is the format a D2D render target requires; DXGI exposes the
    // components to the shader in RGBA order already.
    D3D11_TEXTURE2D_DESC desc = {};
    desc.Width = w;
    desc.Height = h;
    desc.MipLevels = 1;
    desc.ArraySize = 1;
    desc.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
    desc.SampleDesc.Count = 1;
    desc.SampleDesc.Quality = 0;
    desc.Usage = D3D11_USAGE_DEFAULT;
    desc.BindFlags = D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE;
    desc.CPUAccessFlags = 0;
    desc.MiscFlags = 0;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> tex;
    CheckHr(device->CreateTexture2D(&desc, nullptr, tex.GetAddressOf()), "CreateTexture2D");

    Microsoft::WRL::ComPtr<IDXGISurface> surface;
    CheckHr(tex.As(&surface), "ID3D11Texture2D -> IDXGISurface");
    D2D1_RENDER_TARGET_PROPERTIES props = {};
    props.type = D2D1_RENDER_TARGET_TYPE_DEFAULT;
    props.pixelFormat.format = DXGI_FORMAT_B8G8R8A8_UNORM;
    props.pixelFormat.alphaMode = D2D1_ALPHA_MODE_PREMULTIPLIED;
    props.dpiX = 96.0f;
    props.dpiY = 96.0f;
    props.usage = D2D1_RENDER_TARGET_USAGE_NONE;
    props.minLevel = D2D1_FEATURE_LEVEL_DEFAULT;
    Microsoft::WRL::ComPtr<ID2D1RenderTarget> rt;
    CheckHr(d2d_->CreateDxgiSurfaceRenderTarget(surface.Get(), &props, &rt),
            "CreateDxgiSurfaceRenderTarget");

    const std::wstring family = ToWide(spec.fontFamily);
    const float fontPx = baseFontPx * ssFloat;
    IDWriteFontCollection* collection = fonts_ ? static_cast<IDWriteFontCollection*>(fonts_.Get())
                                               : nullptr;
    Microsoft::WRL::ComPtr<IDWriteTextFormat> format;
    CheckHr(dwrite_->CreateTextFormat(
                family.c_str(), collection,
                spec.bold ? DWRITE_FONT_WEIGHT_BOLD : DWRITE_FONT_WEIGHT_NORMAL,
                spec.italic ? DWRITE_FONT_STYLE_ITALIC : DWRITE_FONT_STYLE_NORMAL,
                DWRITE_FONT_STRETCH_NORMAL, fontPx, L"", &format),
            "CreateTextFormat");
    rt->SetTextAntialiasMode(D2D1_TEXT_ANTIALIAS_MODE_GRAYSCALE);

    const std::wstring content = ToWide(spec.content);
    ConfigureHorizontalLayout(format.Get(), content, spec.align);
    DWRITE_PARAGRAPH_ALIGNMENT pa = DWRITE_PARAGRAPH_ALIGNMENT_CENTER;
    if (spec.valign == "top" || spec.valign == "start") {
        pa = DWRITE_PARAGRAPH_ALIGNMENT_NEAR;
    } else if (spec.valign == "bottom" || spec.valign == "end") {
        pa = DWRITE_PARAGRAPH_ALIGNMENT_FAR;
    }
    CheckHr(format->SetParagraphAlignment(pa), "SetParagraphAlignment");

    const float padX = TextPlatePadX(fontPx);
    const float padY = TextPlatePadY(fontPx);
    const float layoutW = TextLayoutWidth(static_cast<float>(w), fontPx);
    const float anchorPad = spec.background[3] > 0.0f ? padY : 0.0f;
    const float layoutH = std::max(static_cast<float>(h) - anchorPad * 2.0f, 1.0f);
    // TextSpec boxes are logical pixels; the render target is supersampled, so size the layout
    // box and plate from the supersampled dimensions above.
    Microsoft::WRL::ComPtr<IDWriteTextLayout> layout;
    CheckHr(dwrite_->CreateTextLayout(content.c_str(), static_cast<UINT32>(content.size()),
                                      format.Get(), layoutW, layoutH, &layout),
            "CreateTextLayout");
    if (spec.underline) {
        DWRITE_TEXT_RANGE range;
        range.startPosition = 0;
        range.length = static_cast<UINT32>(content.size());
        CheckHr(layout->SetUnderline(TRUE, range), "SetUnderline");
    }

    D2D1_COLOR_F color = {};
    color.r = spec.color[0];
    color.g = spec.color[1];
    color.b = spec.color[2];
    color.a = spec.color[3];
    Microsoft::WRL::ComPtr<ID2D1SolidColorBrush> brush;
    CheckHr(rt->CreateSolidColorBrush(&color, nullptr, &brush), "CreateSolidColorBrush");
    Microsoft::WRL::ComPtr<ID2D1SolidColorBrush> bgBrush;
    if (spec.background[3] > 0.0f) {
        D2D1_COLOR_F bg = {};
        bg.r = spec.background[0];
        bg.g = spec.background[1];
        bg.b = spec.background[2];
        bg.a = spec.background[3];
        CheckHr(rt->CreateSolidColorBrush(&bg, nullptr, &bgBrush), "CreateSolidColorBrush(bg)");
    }

    rt->BeginDraw();
    const D2D1_COLOR_F transparent = {0, 0, 0, 0};
    rt->Clear(&transparent);
    if (spec.background[3] > 0.0f && bgBrush) {
        DWRITE_TEXT_METRICS m = {};
        CheckHr(layout->GetMetrics(&m), "GetMetrics");
        const D2D1_RECT_F rect =
            PlateRect(m, static_cast<float>(w), static_cast<float>(h), padX, padY);
        const float rw = std::max(rect.right - rect.left, 0.0f);
        const float rh = std::max(rect.bottom - rect.top, 0.0f);
        const float radius = TextPlateRadius(fontPx, rw, rh);
        D2D1_ROUNDED_RECT rr = {};
        rr.rect = rect;
        rr.radiusX = radius;
        rr.radiusY = radius;
        rt->FillRoundedRectangle(&rr, bgBrush.Get());
    }
    D2D_POINT_2F origin = {padX, anchorPad};
    rt->DrawTextLayout(origin, layout.Get(), brush.Get(), D2D1_DRAW_TEXT_OPTIONS_NONE);
    CheckHr(rt->EndDraw(nullptr, nullptr), "EndDraw");

    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> srv;
    CheckHr(device->CreateShaderResourceView(tex.Get(), nullptr, &srv),
            "CreateShaderResourceView");
    return srv;
}

} // namespace windowrec
