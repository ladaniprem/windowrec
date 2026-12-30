#ifndef __STDC_CONSTANT_MACROS
#define __STDC_CONSTANT_MACROS
#endif

#include <windows.h>

#include <mutex>
#include <stdexcept>
#include <string>

#include <initguid.h>
#include <wincodec.h>
#include <wrl/client.h>

#include "image_decode.h"

namespace windowrec {
namespace {

void EnsureCom() {
    static std::once_flag once;
    std::call_once(once, [] {
        const HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
        (void)hr; // RPC_E_CHANGED_MODE is acceptable if the host chose another model.
    });
}

void CheckHr(HRESULT hr, const char* what) {
    if (FAILED(hr)) {
        throw std::runtime_error(std::string(what) + " (HRESULT " +
                                 std::to_string(static_cast<unsigned>(hr)) + ")");
    }
}

Microsoft::WRL::ComPtr<IWICImagingFactory> CreateFactory() {
    EnsureCom();
    Microsoft::WRL::ComPtr<IWICImagingFactory> factory;
    CheckHr(CoCreateInstance(CLSID_WICImagingFactory2, nullptr, CLSCTX_INPROC_SERVER,
                             IID_PPV_ARGS(&factory)),
            "CoCreateInstance(WICImagingFactory2)");
    return factory;
}

RgbaPixels DecodeFromStream(IWICImagingFactory* factory, IWICStream* stream) {
    Microsoft::WRL::ComPtr<IWICBitmapDecoder> decoder;
    CheckHr(factory->CreateDecoderFromStream(stream, nullptr, WICDecodeMetadataCacheOnLoad,
                                             decoder.GetAddressOf()),
            "CreateDecoderFromStream");
    Microsoft::WRL::ComPtr<IWICBitmapFrameDecode> frame;
    CheckHr(decoder->GetFrame(0, frame.GetAddressOf()), "IWICBitmapDecoder::GetFrame");

    Microsoft::WRL::ComPtr<IWICFormatConverter> converter;
    CheckHr(factory->CreateFormatConverter(converter.GetAddressOf()),
            "CreateFormatConverter");
    CheckHr(converter->Initialize(frame.Get(), GUID_WICPixelFormat32bppBGRA,
                                  WICBitmapDitherTypeNone, nullptr, 0.0,
                                  WICBitmapPaletteTypeCustom),
            "IWICFormatConverter::Initialize");

    UINT width = 0;
    UINT height = 0;
    CheckHr(converter->GetSize(&width, &height), "IWICFormatConverter::GetSize");
    if (width == 0 || height == 0) throw std::runtime_error("decoded image has zero size");

    RgbaPixels out;
    out.width = width;
    out.height = height;
    out.pixels.resize(static_cast<size_t>(width) * height * 4);
    const UINT stride = width * 4;
    const UINT bufferSize = stride * height;
    CheckHr(converter->CopyPixels(nullptr, stride, bufferSize, out.pixels.data()),
            "IWICFormatConverter::CopyPixels");

    // WIC outputs BGRA; swap to RGBA in place.
    for (size_t i = 0; i + 3 < out.pixels.size(); i += 4) {
        const uint8_t b = out.pixels[i];
        out.pixels[i] = out.pixels[i + 2];
        out.pixels[i + 2] = b;
    }
    return out;
}

std::wstring WideFromUtf8(const std::string& utf8) {
    if (utf8.empty()) return std::wstring();
    int n = MultiByteToWideChar(CP_UTF8, 0, utf8.data(), static_cast<int>(utf8.size()), nullptr, 0);
    std::wstring out(static_cast<size_t>(n), L'\0');
    MultiByteToWideChar(CP_UTF8, 0, utf8.data(), static_cast<int>(utf8.size()), out.data(), n);
    return out;
}

} // namespace

RgbaPixels DecodeImageBytes(const uint8_t* bytes, size_t size) {
    if (!bytes || size == 0) throw std::runtime_error("empty image bytes");
    if (size > 0xFFFFFFFFu) throw std::runtime_error("image too large for WIC stream");
    auto factory = CreateFactory();
    Microsoft::WRL::ComPtr<IWICStream> stream;
    CheckHr(factory->CreateStream(stream.GetAddressOf()), "WIC CreateStream");
    CheckHr(stream->InitializeFromMemory(const_cast<BYTE*>(bytes), static_cast<DWORD>(size)),
            "IWICStream::InitializeFromMemory");
    return DecodeFromStream(factory.Get(), stream.Get());
}

RgbaPixels DecodeImageFile(const std::string& path) {
    auto factory = CreateFactory();
    Microsoft::WRL::ComPtr<IWICStream> stream;
    CheckHr(factory->CreateStream(stream.GetAddressOf()), "WIC CreateStream");
    const std::wstring wide = WideFromUtf8(path);
    CheckHr(stream->InitializeFromFilename(wide.c_str(), GENERIC_READ),
            "IWICStream::InitializeFromFilename");
    return DecodeFromStream(factory.Get(), stream.Get());
}

RgbaPixels LoadImagePixels(const std::string& pathOrDataUri) {
    if (const auto bytes = DecodeDataUri(pathOrDataUri)) {
        return DecodeImageBytes(bytes->data(), bytes->size());
    }
    return DecodeImageFile(pathOrDataUri);
}

} // namespace windowrec
