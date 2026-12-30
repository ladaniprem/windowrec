#pragma once

#include <cstdint>
#include <string>

namespace windowrec {

// Summary of a stream-copy remux, for logging by the caller.
struct RemuxStats {
    uint64_t packets = 0;
    uint32_t streams = 0;
    double wallSec = 0.0;
};

// Copies `input` to `output` through the Matroska muxer without re-encoding,
// giving a MediaRecorder WebM stream the Cues/SeekHead it lacks. `output` must
// be a distinct temporary path; the caller renames it over the original only
// once the remux succeeds. Throws std::runtime_error on failure.
RemuxStats RemuxToSeekableMatroska(const std::string& input, const std::string& output);

} // namespace windowrec
