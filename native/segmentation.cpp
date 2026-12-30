#include <windows.h>

#include "segmentation.h"

#include <algorithm>
#include <cstdlib>
#include <filesystem>
#include <stdexcept>
#include <string>

#include <onnxruntime_c_api.h>

namespace windowrec {
namespace {

void CheckStatus(const OrtApi* api, OrtStatus* status, const char* what) {
    if (!status) return;
    const std::string msg = api->GetErrorMessage(status);
    api->ReleaseStatus(status);
    throw std::runtime_error(std::string(what) + ": " + msg);
}

std::wstring Utf8ToWide(const std::string& utf8) {
    if (utf8.empty()) return std::wstring();
    int n = MultiByteToWideChar(CP_UTF8, 0, utf8.data(), static_cast<int>(utf8.size()), nullptr, 0);
    std::wstring out(n, L'\0');
    MultiByteToWideChar(CP_UTF8, 0, utf8.data(), static_cast<int>(utf8.size()), out.data(), n);
    return out;
}

struct SessionOptionsGuard {
    const OrtApi* api;
    OrtSessionOptions* p = nullptr;
    explicit SessionOptionsGuard(const OrtApi* a) : api(a) {}
    ~SessionOptionsGuard() {
        if (p) api->ReleaseSessionOptions(p);
    }
};

struct ValueGuard {
    const OrtApi* api;
    OrtValue* p = nullptr;
    explicit ValueGuard(const OrtApi* a) : api(a) {}
    ~ValueGuard() {
        if (p) api->ReleaseValue(p);
    }
};

struct TensorInfoGuard {
    const OrtApi* api;
    OrtTensorTypeAndShapeInfo* p = nullptr;
    explicit TensorInfoGuard(const OrtApi* a) : api(a) {}
    ~TensorInfoGuard() {
        if (p) api->ReleaseTensorTypeAndShapeInfo(p);
    }
};

} // namespace

bool Segmenter::RuntimeAvailable() {
    const wchar_t* path = _wgetenv(L"ORT_DYLIB_PATH");
    if (!path || !*path) return false;
    std::error_code ec;
    return std::filesystem::is_regular_file(std::filesystem::path(path), ec);
}

std::unique_ptr<Segmenter> Segmenter::Load(const std::string& modelPath) {
    std::error_code ec;
    if (!std::filesystem::is_regular_file(std::filesystem::path(modelPath), ec)) {
        throw std::runtime_error("segmentation model is missing: " + modelPath);
    }
    if (!RuntimeAvailable()) {
        throw std::runtime_error(
            "ONNX Runtime library not found (ORT_DYLIB_PATH) - the effect stays disabled");
    }
    const std::wstring libPath(_wgetenv(L"ORT_DYLIB_PATH"));
    HMODULE lib = LoadLibraryW(libPath.c_str());
    if (!lib) {
        throw std::runtime_error("could not load ONNX Runtime library: " + std::to_string(GetLastError()));
    }

    auto getApiBase = reinterpret_cast<const OrtApiBase* (*)()>(GetProcAddress(lib, "OrtGetApiBase"));
    if (!getApiBase) {
        FreeLibrary(lib);
        throw std::runtime_error("OrtGetApiBase is missing from the ONNX Runtime library");
    }
    const OrtApiBase* base = getApiBase();
    const OrtApi* api = base ? base->GetApi(ORT_API_VERSION) : nullptr;
    if (!api) {
        FreeLibrary(lib);
        throw std::runtime_error("OrtGetApiBase::GetApi returned NULL for this ONNX Runtime version");
    }

    std::unique_ptr<Segmenter> seg(new Segmenter());
    seg->api_ = api;
    seg->library_ = lib;
    seg->inputScratch_.assign(
        static_cast<size_t>(kSegmentationModelWidth) * kSegmentationModelHeight * 3, 0.0f);
    seg->maskScratch_.assign(
        static_cast<size_t>(kSegmentationModelWidth) * kSegmentationModelHeight, 0);

    CheckStatus(api, api->CreateEnv(ORT_LOGGING_LEVEL_WARNING, "windowrec", &seg->env_),
                "CreateEnv");
    SessionOptionsGuard so{api};
    CheckStatus(api, api->CreateSessionOptions(&so.p), "CreateSessionOptions");
    CheckStatus(api, api->SetIntraOpNumThreads(so.p, 2), "SetIntraOpNumThreads");
    CheckStatus(api, api->SetInterOpNumThreads(so.p, 1), "SetInterOpNumThreads");
    CheckStatus(api, api->SetSessionGraphOptimizationLevel(so.p, ORT_ENABLE_ALL),
                "SetSessionGraphOptimizationLevel");

    const std::wstring wideModel = Utf8ToWide(modelPath);
    CheckStatus(api, api->CreateSession(seg->env_, wideModel.c_str(), so.p, &seg->session_),
                "CreateSession");

    CheckStatus(api,
                api->CreateCpuMemoryInfo(OrtArenaAllocator, OrtMemTypeDefault, &seg->memoryInfo_),
                "CreateCpuMemoryInfo");
    return seg;
}

Segmenter::~Segmenter() {
    if (api_) {
        if (session_) api_->ReleaseSession(session_);
        if (memoryInfo_) api_->ReleaseMemoryInfo(memoryInfo_);
        if (env_) api_->ReleaseEnv(env_);
    }
    if (library_) FreeLibrary(static_cast<HMODULE>(library_));
}

const std::vector<uint8_t>& Segmenter::Run(const std::vector<uint8_t>& rgb) {
    const size_t expected =
        static_cast<size_t>(kSegmentationModelWidth) * kSegmentationModelHeight * 3;
    if (rgb.size() != expected) {
        throw std::runtime_error("segmentation frame is " + std::to_string(rgb.size()) +
                                 " bytes, expected " + std::to_string(expected));
    }
    for (size_t i = 0; i < expected; ++i) {
        inputScratch_[i] = static_cast<float>(rgb[i]) * (1.0f / 255.0f);
    }

    const int64_t shape[4] = {1, static_cast<int64_t>(kSegmentationModelHeight),
                              static_cast<int64_t>(kSegmentationModelWidth), 3};
    ValueGuard input{api_};
    CheckStatus(api_,
                api_->CreateTensorWithDataAsOrtValue(
                    memoryInfo_, inputScratch_.data(), inputScratch_.size() * sizeof(float), shape,
                    4, ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT, &input.p),
                "CreateTensorWithDataAsOrtValue(input)");

    const char* inputNames[1] = {"input_1"};
    const char* outputNames[1] = {"segment_back"};
    ValueGuard output{api_};
    CheckStatus(api_,
                api_->Run(session_, nullptr, inputNames, &input.p, 1, outputNames, 1, &output.p),
                "Run(segmentation)");

    TensorInfoGuard info{api_};
    CheckStatus(api_, api_->GetTensorTypeAndShape(output.p, &info.p), "GetTensorTypeAndShape");
    size_t count = 0;
    CheckStatus(api_, api_->GetTensorShapeElementCount(info.p, &count),
                "GetTensorShapeElementCount");
    if (count != maskScratch_.size()) {
        throw std::runtime_error("segmentation mask has " + std::to_string(count) +
                                 " values, expected " + std::to_string(maskScratch_.size()));
    }
    float* values = nullptr;
    CheckStatus(api_, api_->GetTensorMutableData(output.p, reinterpret_cast<void**>(&values)),
                "GetTensorMutableData");
    for (size_t i = 0; i < count; ++i) {
        const float v = std::clamp(values[i], 0.0f, 1.0f);
        maskScratch_[i] = static_cast<uint8_t>(v * 255.0f);
    }
    return maskScratch_;
}

} // namespace windowrec
