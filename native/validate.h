#pragma once

#include <cstdint>
#include <functional>
#include <stdexcept>
#include <string>

namespace windowrec {

// Thrown when the caller's cancellation predicate asks the validation scan to
// stop (mirrors export_control::ExportCancelled).
struct ExportCancelled : std::runtime_error {
    ExportCancelled() : std::runtime_error("export cancelled") {}
};

// Counts actual displayable video frames in an exported container, decoding
// discard-marked preroll without accepting it, draining delayed frames at EOF,
// and checking cancellation between packets. firstOnly stops at the first
// displayable frame (publication check); otherwise counts the whole file.
// Throws std::runtime_error on I/O/decode failures, ExportCancelled on cancel,
// and "'The exported video has no decodable displayable frames...'" when none.
uint64_t DecodeDisplayableVideoFrames(const std::string& path, bool firstOnly,
                                      const std::function<bool()>& isCancelled = nullptr);

// Publication check: verify at least one displayable decoded frame exists.
void ValidateExportedVideoFrame(const std::string& path,
                                const std::function<bool()>& isCancelled = nullptr);

} // namespace windowrec
