#pragma once

#include <array>
#include <cstdint>
#include <optional>
#include <string>
#include <vector>

namespace windowrec {

struct SceneRectF {
    float x = 0.0f;
    float y = 0.0f;
    float width = 1.0f;
    float height = 1.0f;
};

struct ResolvedClipLayoutConfig {
    std::optional<SceneRectF> screenRect;
    std::optional<SceneRectF> webcamRect;
    float screenRadiusFrac = -1.0f;
    float webcamRadiusFrac = -1.0f;
    std::string webcamShape;
};

struct ClickSoundHit {
    float timeSec = 0.0f;
    float gain = 1.0f;
    bool release = false;
};

struct ClickSoundConfig {
    bool present = false;
    std::string downPath;
    std::string upPath;
    std::vector<ClickSoundHit> hits;
};

struct AudioTrackConfig {
    std::string path;
    float startSec = 0.0f;
    float gainDb = 0.0f;
    float trimStartSec = 0.0f;
    float trimEndSec = 0.0f;
    float fadeInSec = 0.0f;
    float fadeOutSec = 0.0f;
    std::string kind;
};

struct AnnotationConfig {
    std::string id;
    int clipIndex = -1;
    float startSec = 0.0f;
    float endSec = 0.0f;
    std::string kind;
    bool frameSpace = false;
    float x = 0.0f;
    float y = 0.0f;
    float w = 0.0f;
    float h = 0.0f;
    int zIndex = 0;
    std::string content;
    std::string color;
    std::string backgroundColor;
    float fontSizeRel = 0.05f;
    std::string fontFamily = "Inter";
    std::string fontWeight;
    std::string fontStyle;
    std::string textDecoration;
    std::string textAlign = "center";
    std::string verticalAlign = "center";
    std::string animation;
    std::string imagePath;
    std::string figureDirection = "right";
    std::string figureColor = "#FFFFFF";
    float figureStrokeWidth = 6.0f;
    bool blurMosaic = false;
    bool blurOval = false;
    float blurAmount = 20.0f;
    std::string blurColor = "black";
};

struct SpeedRegionConfig {
    int clipIndex = -1;
    float startSec = 0.0f;
    float endSec = 0.0f;
    double speed = 1.0;
};

struct CameraFullscreenRegionConfig {
    int clipIndex = -1;
    float startSec = 0.0f;
    float endSec = 0.0f;
    bool continuesBefore = false;
    bool continuesAfter = false;
};

struct ZoomRegionConfig {
    int clipIndex = -1;
    float startSec = 0.0f;
    float endSec = 0.0f;
    float scale = 1.0f;
    float focusX = 0.5f;
    float focusY = 0.5f;
    bool underTrim = false;
    std::string rotation;
};

struct LayoutRegionConfig {
    int clipIndex = 0;
    float startSec = 0.0f;
    float endSec = 0.0f;
    ResolvedClipLayoutConfig layout;
    bool hasFrom = false;
    ResolvedClipLayoutConfig from;
    float transitionStartSec = 0.0f;
    float transitionSec = 0.0f;
};

struct SceneConfig {
    bool valid = false;
    std::array<float, 4> backgroundColor = {0.10f, 0.11f, 0.14f, 1.0f};
    bool hasBackgroundColor = false;
    std::string backgroundKind;
    std::string backgroundMotion;
    std::vector<std::string> backgroundStops;
    std::vector<float> backgroundOffsets;
    float backgroundAngleDeg = 0.0f;
    std::string backgroundPath;
    std::string layoutPreset;
    std::optional<SceneRectF> screenRect;
    std::optional<SceneRectF> webcamRect;
    float screenRadiusFrac = -1.0f;
    float webcamRadiusFrac = -1.0f;
    bool webcamMirror = false;
    bool cursorShow = true;
    bool cursorAutoHide = false;
    float cursorSize = 1.0f;
    std::string frameKind;
    std::string frameTheme;
    std::string webcamShape;
    uint32_t outputWidth = 1920;
    uint32_t outputHeight = 1080;
    std::vector<std::optional<ResolvedClipLayoutConfig>> clipLayouts;
    std::vector<LayoutRegionConfig> layoutRegions;
    std::vector<ZoomRegionConfig> zoomRegions;
    std::vector<AnnotationConfig> annotations;
    std::vector<AudioTrackConfig> audioTracks;
    ClickSoundConfig clickSound;
    std::vector<std::optional<SceneRectF>> cropByClip;
    std::vector<int> rotationByClip;
    std::vector<CameraFullscreenRegionConfig> cameraFullscreenRegions;
    std::vector<SpeedRegionConfig> speedRegions;
    std::string webcamEffectMode;
    float webcamEffectBlur = 0.5f;
    std::string webcamEffectModelPath;
    std::string webcamBgKind;
    std::string webcamBgColor;
    std::string webcamBgPath;
    std::string webcamBgMotion;
    float webcamBgAngle = 0.0f;
    std::vector<std::string> webcamBgStops;
    std::vector<float> webcamBgOffsets;
};

struct PreviewLayout {
    float bg[4] = {0.10f, 0.11f, 0.14f, 1.0f};
    std::string backgroundKind;
    std::string backgroundMotion;
    std::vector<std::string> backgroundStops;
    std::vector<float> backgroundOffsets;
    float backgroundAngleDeg = 0.0f;
    std::string backgroundPath;
    float screenDst[4] = {0.0f, 0.0f, 1.0f, 1.0f};
    float screenRadiusPx = 0.0f;
    bool drawWebcam = true;
    float webcamDst[4] = {0.0f, 0.0f, 0.0f, 0.0f};
    float webcamRadiusPx = 0.0f;
    bool webcamMirror = false;
    float zoomSrc[4] = {0.0f, 0.0f, 1.0f, 1.0f};
    float zoomScale = 1.0f;
    std::string frameKind;
    std::string frameTheme;
    bool screenTilt = false;
    float tiltRot[3] = {0.0f, 0.0f, 0.0f};
    std::string webcamEffectMode;
    float webcamEffectBlur = 0.5f;
    std::string webcamEffectModelPath;
    std::string webcamBgKind;
    std::string webcamBgColor;
    std::string webcamBgPath;
    std::string webcamBgMotion;
    float webcamBgAngle = 0.0f;
    std::vector<std::string> webcamBgStops;
    std::vector<float> webcamBgOffsets;
    std::vector<AnnotationConfig> annotations;
};

// Parses the subset of SceneDescription needed by the preview/export
// compositor: background colour and layout preset/rects.
SceneConfig ParseSceneConfig(const std::string& json);

// Resolves the scene's layout at render size w x h (preset fallbacks mirror
// framegeometry::PresetPlacements).
PreviewLayout ResolvePreviewLayout(const SceneConfig& config, uint32_t width, uint32_t height,
                                   int clipIndex = -1, double sourceTimeSec = -1.0);

} // namespace windowrec
