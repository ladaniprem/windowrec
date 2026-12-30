#pragma once

#include <cstdint>
#include <string>

#include <d3d11.h>
#include <d2d1.h>
#include <dwrite.h>
#include <dwrite_3.h>
#include <wrl/client.h>

namespace windowrec {

// Everything the Windows text rasterizer needs; mirrors text_windows::TextSpec.
struct TextSpec {
    std::string content;          // UTF-8
    float color[4] = {1, 1, 1, 1};
    float background[4] = {0, 0, 0, 0};
    float fontSizePx = 32;
    std::string fontFamily = "Inter";
    bool bold = false;
    bool italic = false;
    bool underline = false;
    std::string align = "center";  // left | center | right
    std::string valign = "center"; // top | center | bottom
    uint32_t boxPx[2] = {400, 120};
};

// DirectWrite/Direct2D text rasterizer on the compositor's D3D11 device.
// Background plates use the shared text_plate box model.
class TextRasterizer {
public:
    TextRasterizer();

    // Rasterizes spec into a new B8G8R8A8 render-target texture and returns its
    // SRV. Throws std::runtime_error on empty text or D2D/DWrite failure.
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> Rasterize(ID3D11Device* device,
                                                               const TextSpec& spec) const;

private:
    Microsoft::WRL::ComPtr<ID2D1Factory> d2d_;
    Microsoft::WRL::ComPtr<IDWriteFactory> dwrite_;
    // Embedded font collection from WINDOWREC_FONTS_DIR; null = system fonts.
    Microsoft::WRL::ComPtr<IDWriteFontCollection1> fonts_;
};

// Pure helpers shared with tests.
float TextPlatePadX(float fontPx);
float TextPlatePadY(float fontPx);
float TextPlateRadius(float fontPx, float plateW, float plateH);
float TextLayoutWidth(float boxW, float fontPx);

} // namespace windowrec
