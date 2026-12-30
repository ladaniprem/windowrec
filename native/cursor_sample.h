#pragma once

#include <string>

namespace windowrec {

// Samples a `.cursor.json` track through the Go bridge (`WindowrecCursorSample`).
// Returns false when the bridge/file/track is unavailable, the cursor is hidden
// at that time, or opacity is zero. Coordinates are normalized 0..1.
bool SampleCursor(const std::string& path, double timeSec, bool autoHide, float* outX,
                  float* outY, float* outOpacity);

} // namespace windowrec
