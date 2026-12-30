#pragma once

#include <cstdint>
#include <memory>
#include <string>
#include <vector>

struct OrtApi;
struct OrtEnv;
struct OrtSession;
struct OrtMemoryInfo;

namespace windowrec {

constexpr uint32_t kSegmentationModelWidth = 256;
constexpr uint32_t kSegmentationModelHeight = 144;

// Webcam subject segmentation backed by the vendored ONNX model. The runtime
// library is loaded dynamically from ORT_DYLIB_PATH, matching ort's
// load-dynamic setup; the C API pointer keeps the session layout independent
// of the linked import library.
class Segmenter {
public:
    // True only when ORT_DYLIB_PATH points to an existing file.
    static bool RuntimeAvailable();

    // Loads model_path with intra_op=2, inter_op=1. Throws std::runtime_error
    // when the model is missing, the runtime is unavailable, or loading fails.
    static std::unique_ptr<Segmenter> Load(const std::string& modelPath);

    ~Segmenter();
    Segmenter(const Segmenter&) = delete;
    Segmenter& operator=(const Segmenter&) = delete;

    // rgb is kSegmentationModelWidth * kSegmentationModelHeight * 3 bytes of
    // interleaved RGB. Returns the reused 0..255 subject mask (255 = subject).
    const std::vector<uint8_t>& Run(const std::vector<uint8_t>& rgb);

private:
    Segmenter() = default;

    const OrtApi* api_ = nullptr;
    void* library_ = nullptr;
    OrtEnv* env_ = nullptr;
    OrtSession* session_ = nullptr;
    OrtMemoryInfo* memoryInfo_ = nullptr;
    std::vector<float> inputScratch_;
    std::vector<uint8_t> maskScratch_;
};

} // namespace windowrec
