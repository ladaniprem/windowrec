#include "scene_config.h"

#include <algorithm>
#include <cctype>
#include <cmath>
#include <cstdlib>
#include <map>
#include <stdexcept>
#include <string>
#include <vector>

#include "live_state.h"

namespace windowrec {
namespace {

struct Json {
    enum class Type { Null, Bool, Number, String, Array, Object };
    Type type = Type::Null;
    bool boolean = false;
    double number = 0.0;
    std::string string;
    std::vector<Json> array;
    std::map<std::string, Json> object;

    const Json* Get(const std::string& key) const {
        if (type != Type::Object) return nullptr;
        const auto found = object.find(key);
        return found == object.end() ? nullptr : &found->second;
    }
    bool IsNumber() const { return type == Type::Number; }
    bool IsString() const { return type == Type::String; }
    bool IsBool() const { return type == Type::Bool; }
    double Num() const { return type == Type::Number ? number : 0.0; }
    float F() const { return static_cast<float>(Num()); }
    const std::string& Str() const { return string; }
};

class Parser {
public:
    explicit Parser(const std::string& text) : text_(text) {}

    Json Parse() {
        SkipWs();
        Json value = ParseValue();
        SkipWs();
        return value;
    }

private:
    void SkipWs() {
        while (pos_ < text_.size() && std::isspace(static_cast<unsigned char>(text_[pos_]))) ++pos_;
    }

    bool Consume(char c) {
        SkipWs();
        if (pos_ < text_.size() && text_[pos_] == c) {
            ++pos_;
            return true;
        }
        return false;
    }

    std::string ParseString() {
        std::string out;
        if (!Consume('"')) throw std::runtime_error("json: expected string");
        while (pos_ < text_.size()) {
            char c = text_[pos_++];
            if (c == '"') return out;
            if (c != '\\') {
                out.push_back(c);
                continue;
            }
            if (pos_ >= text_.size()) break;
            char esc = text_[pos_++];
            switch (esc) {
                case '"': out.push_back('"'); break;
                case '\\': out.push_back('\\'); break;
                case '/': out.push_back('/'); break;
                case 'b': out.push_back('\b'); break;
                case 'f': out.push_back('\f'); break;
                case 'n': out.push_back('\n'); break;
                case 'r': out.push_back('\r'); break;
                case 't': out.push_back('\t'); break;
                case 'u': {
                    if (pos_ + 4 > text_.size()) break;
                    unsigned code = static_cast<unsigned>(
                        std::strtoul(text_.substr(pos_, 4).c_str(), nullptr, 16));
                    pos_ += 4;
                    if (code < 0x80) out.push_back(static_cast<char>(code));
                    else if (code < 0x800) {
                        out.push_back(static_cast<char>(0xC0 | (code >> 6)));
                        out.push_back(static_cast<char>(0x80 | (code & 0x3F)));
                    } else {
                        out.push_back(static_cast<char>(0xE0 | (code >> 12)));
                        out.push_back(static_cast<char>(0x80 | ((code >> 6) & 0x3F)));
                        out.push_back(static_cast<char>(0x80 | (code & 0x3F)));
                    }
                    break;
                }
                default: out.push_back(esc); break;
            }
        }
        throw std::runtime_error("json: unterminated string");
    }

    Json ParseValue() {
        SkipWs();
        if (pos_ >= text_.size()) throw std::runtime_error("json: unexpected end");
        const char c = text_[pos_];
        if (c == '{') {
            ++pos_;
            Json out;
            out.type = Json::Type::Object;
            SkipWs();
            if (Consume('}')) return out;
            while (true) {
                SkipWs();
                std::string key = ParseString();
                if (!Consume(':')) throw std::runtime_error("json: expected ':'");
                out.object[key] = ParseValue();
                SkipWs();
                if (Consume('}')) break;
                if (!Consume(',')) throw std::runtime_error("json: expected ',' or '}'");
            }
            return out;
        }
        if (c == '[') {
            ++pos_;
            Json out;
            out.type = Json::Type::Array;
            SkipWs();
            if (Consume(']')) return out;
            while (true) {
                out.array.push_back(ParseValue());
                SkipWs();
                if (Consume(']')) break;
                if (!Consume(',')) throw std::runtime_error("json: expected ',' or ']'");
            }
            return out;
        }
        if (c == '"') {
            Json out;
            out.type = Json::Type::String;
            out.string = ParseString();
            return out;
        }
        if (text_.compare(pos_, 4, "true") == 0) {
            pos_ += 4;
            Json out;
            out.type = Json::Type::Bool;
            out.boolean = true;
            return out;
        }
        if (text_.compare(pos_, 5, "false") == 0) {
            pos_ += 5;
            Json out;
            out.type = Json::Type::Bool;
            out.boolean = false;
            return out;
        }
        if (text_.compare(pos_, 4, "null") == 0) {
            pos_ += 4;
            return Json{};
        }
        const char* begin = text_.c_str() + pos_;
        char* end = nullptr;
        const double number = std::strtod(begin, &end);
        if (end == begin) throw std::runtime_error("json: invalid value");
        pos_ = static_cast<size_t>(end - text_.c_str());
        Json out;
        out.type = Json::Type::Number;
        out.number = number;
        return out;
    }

    const std::string& text_;
    size_t pos_ = 0;
};

std::optional<SceneRectF> ReadRect(const Json* object) {
    if (!object || object->type != Json::Type::Object) return std::nullopt;
    const Json* x = object->Get("x");
    const Json* y = object->Get("y");
    const Json* width = object->Get("width");
    const Json* height = object->Get("height");
    if (!x || !y || !width || !height) return std::nullopt;
    SceneRectF rect;
    rect.x = x->F();
    rect.y = y->F();
    rect.width = width->F();
    rect.height = height->F();
    return rect;
}

ResolvedClipLayoutConfig ReadClipLayout(const Json* object) {
    ResolvedClipLayoutConfig clip;
    if (!object || object->type != Json::Type::Object) return clip;
    clip.screenRect = ReadRect(object->Get("screenRect"));
    clip.webcamRect = ReadRect(object->Get("webcamRect"));
    if (const Json* v = object->Get("screenRadiusFrac"); v && v->IsNumber()) {
        clip.screenRadiusFrac = v->F();
    }
    if (const Json* v = object->Get("webcamRadiusFrac"); v && v->IsNumber()) {
        clip.webcamRadiusFrac = v->F();
    }
    if (const Json* v = object->Get("webcamShape"); v && v->IsString()) {
        clip.webcamShape = v->Str();
    }
    return clip;
}

} // namespace

SceneConfig ParseSceneConfig(const std::string& json) {
    SceneConfig config;
    if (json.empty()) return config;
    try {
        const Json root = Parser(json).Parse();
        if (root.type != Json::Type::Object) return config;
        config.valid = true;
        if (const Json* background = root.Get("background")) {
            if (const Json* kind = background->Get("kind"); kind && kind->IsString()) {
                config.backgroundKind = kind->Str();
            }
            if (const Json* color = background->Get("color"); color && color->IsString()) {
                std::array<float, 4> parsed;
                if (ParseHexColor(color->Str(), &parsed) > 0.0f) {
                    config.backgroundColor = parsed;
                    config.hasBackgroundColor = true;
                }
            }
            if (const Json* motion = background->Get("motion"); motion && motion->IsString()) {
                config.backgroundMotion = motion->Str();
            }
            if (const Json* angle = background->Get("angleDeg"); angle && angle->IsNumber()) {
                config.backgroundAngleDeg = angle->F();
            }
            if (const Json* path = background->Get("path"); path && path->IsString()) {
                config.backgroundPath = path->Str();
            }
            if (const Json* stops = background->Get("stops");
                stops && stops->type == Json::Type::Array) {
                for (const Json& stop : stops->array) {
                    if (stop.IsString()) config.backgroundStops.push_back(stop.Str());
                }
            }
            if (const Json* offsets = background->Get("offsets");
                offsets && offsets->type == Json::Type::Array) {
                for (const Json& offset : offsets->array) {
                    if (offset.IsNumber()) config.backgroundOffsets.push_back(offset.F());
                }
            }
        }
        if (const Json* layout = root.Get("layout")) {
            if (const Json* preset = layout->Get("preset"); preset && preset->IsString()) {
                config.layoutPreset = preset->Str();
            }
            if (const Json* rect = layout->Get("screenRect")) {
                config.screenRect = ReadRect(rect);
            }
            if (const Json* rect = layout->Get("webcamRect")) {
                config.webcamRect = ReadRect(rect);
            }
            if (const Json* value = layout->Get("screenRadiusFrac"); value && value->IsNumber()) {
                config.screenRadiusFrac = value->F();
            }
            if (const Json* value = layout->Get("webcamRadiusFrac"); value && value->IsNumber()) {
                config.webcamRadiusFrac = value->F();
            }
            if (const Json* value = layout->Get("webcamMirror"); value && value->IsBool()) {
                config.webcamMirror = value->boolean;
            }
            if (const Json* value = layout->Get("webcamShape"); value && value->IsString()) {
                config.webcamShape = value->Str();
            }
            if (const Json* perClip = layout->Get("layoutByClip");
                perClip && perClip->type == Json::Type::Array) {
                for (const Json& entry : perClip->array) {
                    if (entry.type != Json::Type::Object) {
                        config.clipLayouts.push_back(std::nullopt);
                        continue;
                    }
                    ResolvedClipLayoutConfig clip;
                    clip.screenRect = ReadRect(entry.Get("screenRect"));
                    clip.webcamRect = ReadRect(entry.Get("webcamRect"));
                    if (const Json* v = entry.Get("screenRadiusFrac"); v && v->IsNumber()) {
                        clip.screenRadiusFrac = v->F();
                    }
                    if (const Json* v = entry.Get("webcamRadiusFrac"); v && v->IsNumber()) {
                        clip.webcamRadiusFrac = v->F();
                    }
                    if (const Json* v = entry.Get("webcamShape"); v && v->IsString()) {
                        clip.webcamShape = v->Str();
                    }
                    config.clipLayouts.push_back(std::move(clip));
                }
            }
        }
        if (const Json* regions = root.Get("layoutRegions");
            regions && regions->type == Json::Type::Array) {
            for (const Json& entry : regions->array) {
                if (entry.type != Json::Type::Object) continue;
                LayoutRegionConfig region;
                if (const Json* v = entry.Get("clipIndex"); v && v->IsNumber()) {
                    region.clipIndex = static_cast<int>(v->Num());
                }
                if (const Json* v = entry.Get("startSec"); v && v->IsNumber()) {
                    region.startSec = v->F();
                }
                if (const Json* v = entry.Get("endSec"); v && v->IsNumber()) {
                    region.endSec = v->F();
                }
                if (const Json* v = entry.Get("transitionStartSec"); v && v->IsNumber()) {
                    region.transitionStartSec = v->F();
                }
                if (const Json* v = entry.Get("transitionSec"); v && v->IsNumber()) {
                    region.transitionSec = v->F();
                }
                region.layout = ReadClipLayout(entry.Get("layout"));
                if (const Json* from = entry.Get("fromLayout");
                    from && from->type == Json::Type::Object) {
                    region.hasFrom = true;
                    region.from = ReadClipLayout(from);
                }
                config.layoutRegions.push_back(std::move(region));
            }
        }
        if (const Json* zooms = root.Get("zoomRegions");
            zooms && zooms->type == Json::Type::Array) {
            for (const Json& entry : zooms->array) {
                if (entry.type != Json::Type::Object) continue;
                ZoomRegionConfig region;
                if (const Json* v = entry.Get("clipIndex"); v && v->IsNumber()) {
                    region.clipIndex = static_cast<int>(v->Num());
                }
                if (const Json* v = entry.Get("startSec"); v && v->IsNumber()) {
                    region.startSec = v->F();
                }
                if (const Json* v = entry.Get("endSec"); v && v->IsNumber()) {
                    region.endSec = v->F();
                }
                if (const Json* v = entry.Get("scale"); v && v->IsNumber()) {
                    region.scale = std::max(1.0f, v->F());
                }
                if (const Json* v = entry.Get("focusX"); v && v->IsNumber()) {
                    region.focusX = v->F();
                }
                if (const Json* v = entry.Get("focusY"); v && v->IsNumber()) {
                    region.focusY = v->F();
                }
                if (const Json* v = entry.Get("underTrim"); v && v->IsBool()) {
                    region.underTrim = v->boolean;
                }
                if (const Json* v = entry.Get("rotation"); v && v->IsString()) {
                    region.rotation = v->Str();
                }
                config.zoomRegions.push_back(region);
            }
        }
        if (const Json* anns = root.Get("annotations"); anns && anns->type == Json::Type::Array) {
            for (const Json& entry : anns->array) {
                if (entry.type != Json::Type::Object) continue;
                AnnotationConfig ann;
                if (const Json* v = entry.Get("id"); v && v->IsString()) ann.id = v->Str();
                if (const Json* v = entry.Get("clipIndex"); v && v->IsNumber()) {
                    ann.clipIndex = static_cast<int>(v->Num());
                }
                if (const Json* v = entry.Get("startSec"); v && v->IsNumber()) ann.startSec = v->F();
                if (const Json* v = entry.Get("endSec"); v && v->IsNumber()) ann.endSec = v->F();
                if (const Json* v = entry.Get("kind"); v && v->IsString()) ann.kind = v->Str();
                if (const Json* v = entry.Get("space"); v && v->IsString() && v->Str() == "frame") {
                    ann.frameSpace = true;
                }
                if (const Json* v = entry.Get("x"); v && v->IsNumber()) ann.x = v->F();
                if (const Json* v = entry.Get("y"); v && v->IsNumber()) ann.y = v->F();
                if (const Json* v = entry.Get("w"); v && v->IsNumber()) ann.w = v->F();
                if (const Json* v = entry.Get("h"); v && v->IsNumber()) ann.h = v->F();
                if (const Json* v = entry.Get("zIndex"); v && v->IsNumber()) {
                    ann.zIndex = static_cast<int>(v->Num());
                }
                if (const Json* v = entry.Get("imagePath"); v && v->IsString()) {
                    ann.imagePath = v->Str();
                }
                if (const Json* figure = entry.Get("figure");
                    figure && figure->type == Json::Type::Object) {
                    if (const Json* v = figure->Get("direction"); v && v->IsString()) {
                        ann.figureDirection = v->Str();
                    }
                    if (const Json* v = figure->Get("color"); v && v->IsString()) {
                        ann.figureColor = v->Str();
                    }
                    if (const Json* v = figure->Get("strokeWidth"); v && v->IsNumber()) {
                        ann.figureStrokeWidth = v->F();
                    }
                }
                if (const Json* blur = entry.Get("blur"); blur && blur->type == Json::Type::Object) {
                    if (const Json* v = blur->Get("style"); v && v->IsString()) {
                        ann.blurMosaic = v->Str() == "mosaic";
                    }
                    if (const Json* v = blur->Get("shape"); v && v->IsString()) {
                        ann.blurOval = v->Str() == "oval";
                    }
                    if (const Json* v = blur->Get("intensity"); v && v->IsNumber()) {
                        ann.blurAmount = v->F();
                    }
                    if (const Json* v = blur->Get("blockSize"); v && v->IsNumber()) {
                        ann.blurAmount = v->F();
                    }
                    if (const Json* v = blur->Get("color"); v && v->IsString()) {
                        ann.blurColor = v->Str();
                    }
                }
                if (const Json* text = entry.Get("text"); text && text->type == Json::Type::Object) {
                    if (const Json* v = text->Get("content"); v && v->IsString()) {
                        ann.content = v->Str();
                    }
                    if (const Json* v = text->Get("color"); v && v->IsString()) ann.color = v->Str();
                    if (const Json* v = text->Get("backgroundColor"); v && v->IsString()) {
                        ann.backgroundColor = v->Str();
                    }
                    if (const Json* v = text->Get("fontSizeRel"); v && v->IsNumber()) {
                        ann.fontSizeRel = v->F();
                    }
                    if (const Json* v = text->Get("fontFamily"); v && v->IsString()) {
                        ann.fontFamily = v->Str();
                    }
                    if (const Json* v = text->Get("fontWeight"); v && v->IsString()) {
                        ann.fontWeight = v->Str();
                    }
                    if (const Json* v = text->Get("fontStyle"); v && v->IsString()) {
                        ann.fontStyle = v->Str();
                    }
                    if (const Json* v = text->Get("textDecoration"); v && v->IsString()) {
                        ann.textDecoration = v->Str();
                    }
                    if (const Json* v = text->Get("textAlign"); v && v->IsString()) {
                        ann.textAlign = v->Str();
                    }
                    if (const Json* v = text->Get("verticalAlign"); v && v->IsString()) {
                        ann.verticalAlign = v->Str();
                    }
                    if (const Json* v = text->Get("animation"); v && v->IsString()) {
                        ann.animation = v->Str();
                    }
                }
                config.annotations.push_back(std::move(ann));
            }
        }
        if (const Json* tracks = root.Get("audioTracks");
            tracks && tracks->type == Json::Type::Array) {
            for (const Json& entry : tracks->array) {
                if (entry.type != Json::Type::Object) continue;
                AudioTrackConfig track;
                if (const Json* v = entry.Get("path"); v && v->IsString()) track.path = v->Str();
                if (const Json* v = entry.Get("startSec"); v && v->IsNumber()) {
                    track.startSec = v->F();
                }
                if (const Json* v = entry.Get("gainDb"); v && v->IsNumber()) {
                    track.gainDb = v->F();
                }
                if (const Json* v = entry.Get("trimStartSec"); v && v->IsNumber()) {
                    track.trimStartSec = v->F();
                }
                if (const Json* v = entry.Get("trimEndSec"); v && v->IsNumber()) {
                    track.trimEndSec = v->F();
                }
                if (const Json* v = entry.Get("fadeInSec"); v && v->IsNumber()) {
                    track.fadeInSec = v->F();
                }
                if (const Json* v = entry.Get("fadeOutSec"); v && v->IsNumber()) {
                    track.fadeOutSec = v->F();
                }
                if (const Json* v = entry.Get("kind"); v && v->IsString()) {
                    track.kind = v->Str();
                }
                if (!track.path.empty() && track.trimEndSec > track.trimStartSec) {
                    config.audioTracks.push_back(std::move(track));
                }
            }
        }
        if (const Json* click = root.Get("clickSound"); click && click->type == Json::Type::Object) {
            config.clickSound.present = true;
            if (const Json* v = click->Get("downPath"); v && v->IsString()) {
                config.clickSound.downPath = v->Str();
            }
            if (const Json* v = click->Get("upPath"); v && v->IsString()) {
                config.clickSound.upPath = v->Str();
            }
            if (const Json* hits = click->Get("hits"); hits && hits->type == Json::Type::Array) {
                for (const Json& entry : hits->array) {
                    if (entry.type != Json::Type::Object) continue;
                    ClickSoundHit hit;
                    if (const Json* v = entry.Get("timeSec"); v && v->IsNumber()) {
                        hit.timeSec = v->F();
                    }
                    if (const Json* v = entry.Get("gain"); v && v->IsNumber()) hit.gain = v->F();
                    if (const Json* v = entry.Get("release"); v && v->IsBool()) {
                        hit.release = v->boolean;
                    }
                    config.clickSound.hits.push_back(hit);
                }
            }
        }
        if (const Json* crops = root.Get("cropByClip"); crops && crops->type == Json::Type::Array) {
            for (const Json& entry : crops->array) {
                config.cropByClip.push_back(ReadRect(&entry));
            }
        }
        if (const Json* rotations = root.Get("rotationByClip");
            rotations && rotations->type == Json::Type::Array) {
            for (const Json& entry : rotations->array) {
                config.rotationByClip.push_back(entry.IsNumber() ? static_cast<int>(entry.Num()) : 0);
            }
        }
        if (const Json* regions = root.Get("cameraFullscreenRegions");
            regions && regions->type == Json::Type::Array) {
            for (const Json& entry : regions->array) {
                if (entry.type != Json::Type::Object) continue;
                CameraFullscreenRegionConfig region;
                if (const Json* v = entry.Get("clipIndex"); v && v->IsNumber()) {
                    region.clipIndex = static_cast<int>(v->Num());
                }
                if (const Json* v = entry.Get("startSec"); v && v->IsNumber()) {
                    region.startSec = v->F();
                }
                if (const Json* v = entry.Get("endSec"); v && v->IsNumber()) {
                    region.endSec = v->F();
                }
                if (const Json* v = entry.Get("continuesBefore"); v && v->IsBool()) {
                    region.continuesBefore = v->boolean;
                }
                if (const Json* v = entry.Get("continuesAfter"); v && v->IsBool()) {
                    region.continuesAfter = v->boolean;
                }
                config.cameraFullscreenRegions.push_back(region);
            }
        }
        if (const Json* effects = root.Get("effects"); effects && effects->type == Json::Type::Object) {
            if (const Json* v = effects->Get("frame"); v && v->IsString()) {
                config.frameKind = v->Str();
            }
            if (const Json* v = effects->Get("frameTheme"); v && v->IsString()) {
                config.frameTheme = v->Str();
            }
        }
        if (const Json* speeds = root.Get("speedRegions");
            speeds && speeds->type == Json::Type::Array) {
            for (const Json& entry : speeds->array) {
                if (entry.type != Json::Type::Object) continue;
                SpeedRegionConfig region;
                if (const Json* v = entry.Get("clipIndex"); v && v->IsNumber()) {
                    region.clipIndex = static_cast<int>(v->Num());
                }
                if (const Json* v = entry.Get("startSec"); v && v->IsNumber()) {
                    region.startSec = v->F();
                }
                if (const Json* v = entry.Get("endSec"); v && v->IsNumber()) {
                    region.endSec = v->F();
                }
                if (const Json* v = entry.Get("speed"); v && v->IsNumber()) {
                    region.speed = v->Num();
                }
                if (region.speed <= 0.0 || !std::isfinite(region.speed)) region.speed = 1.0;
                if (region.endSec > region.startSec) {
                    config.speedRegions.push_back(region);
                }
            }
        }
        if (const Json* fx = root.Get("webcamEffect"); fx && fx->type == Json::Type::Object) {
            if (const Json* v = fx->Get("mode"); v && v->IsString()) {
                config.webcamEffectMode = v->Str();
            }
            if (const Json* v = fx->Get("blurIntensity"); v && v->IsNumber()) {
                config.webcamEffectBlur = v->F();
            }
            if (const Json* v = fx->Get("modelPath"); v && v->IsString()) {
                config.webcamEffectModelPath = v->Str();
            }
            if (const Json* bg = fx->Get("background"); bg && bg->type == Json::Type::Object) {
                if (const Json* v = bg->Get("kind"); v && v->IsString()) config.webcamBgKind = v->Str();
                if (const Json* v = bg->Get("color"); v && v->IsString()) config.webcamBgColor = v->Str();
                if (const Json* v = bg->Get("path"); v && v->IsString()) config.webcamBgPath = v->Str();
                if (const Json* v = bg->Get("motion"); v && v->IsString()) config.webcamBgMotion = v->Str();
                if (const Json* v = bg->Get("angleDeg"); v && v->IsNumber()) config.webcamBgAngle = v->F();
                if (const Json* stops = bg->Get("stops"); stops && stops->type == Json::Type::Array) {
                    for (const Json& stop : stops->array) {
                        if (stop.IsString()) config.webcamBgStops.push_back(stop.Str());
                    }
                }
                if (const Json* offsets = bg->Get("offsets");
                    offsets && offsets->type == Json::Type::Array) {
                    for (const Json& offset : offsets->array) {
                        if (offset.IsNumber()) config.webcamBgOffsets.push_back(offset.F());
                    }
                }
            }
        }
        if (const Json* cursor = root.Get("cursor")) {
            if (const Json* show = cursor->Get("show"); show && show->IsBool()) {
                config.cursorShow = show->boolean;
            }
            if (const Json* autoHide = cursor->Get("autoHide");
                autoHide && autoHide->IsBool()) {
                config.cursorAutoHide = autoHide->boolean;
            }
            if (const Json* size = cursor->Get("size"); size && size->IsNumber()) {
                config.cursorSize = size->F();
            }
        }
        if (const Json* output = root.Get("output")) {
            if (const Json* w = output->Get("width"); w && w->IsNumber() && w->F() > 0.0f) {
                config.outputWidth =
                    static_cast<uint32_t>(std::max(1.0f, std::round(w->F())));
            }
            if (const Json* h = output->Get("height"); h && h->IsNumber() && h->F() > 0.0f) {
                config.outputHeight =
                    static_cast<uint32_t>(std::max(1.0f, std::round(h->F())));
            }
        }
    } catch (...) {
        config.valid = false;
    }
    return config;
}

PreviewLayout ResolvePreviewLayout(const SceneConfig& config, uint32_t width, uint32_t height,
                                   int clipIndex, double sourceTimeSec) {
    PreviewLayout layout;
    for (int i = 0; i < 4; ++i) layout.bg[i] = config.backgroundColor[i];
    layout.backgroundKind = config.backgroundKind;
    layout.backgroundMotion = config.backgroundMotion;
    layout.backgroundStops = config.backgroundStops;
    layout.backgroundOffsets = config.backgroundOffsets;
    layout.backgroundAngleDeg = config.backgroundAngleDeg;
    layout.backgroundPath = config.backgroundPath;
    layout.frameKind = config.frameKind;
    layout.frameTheme = config.frameTheme;
    layout.webcamEffectMode = config.webcamEffectMode;
    layout.webcamEffectBlur = config.webcamEffectBlur;
    layout.webcamEffectModelPath = config.webcamEffectModelPath;
    layout.webcamBgKind = config.webcamBgKind;
    layout.webcamBgColor = config.webcamBgColor;
    layout.webcamBgPath = config.webcamBgPath;
    layout.webcamBgMotion = config.webcamBgMotion;
    layout.webcamBgAngle = config.webcamBgAngle;
    layout.webcamBgStops = config.webcamBgStops;
    layout.webcamBgOffsets = config.webcamBgOffsets;
    const float w = std::max(1.0f, static_cast<float>(width));
    const float h = std::max(1.0f, static_cast<float>(height));

    std::optional<SceneRectF> screenRect = config.screenRect;
    std::optional<SceneRectF> webcamRect = config.webcamRect;
    float screenRadiusFrac = config.screenRadiusFrac;
    float webcamRadiusFrac = config.webcamRadiusFrac;
    std::string webcamShape = config.webcamShape;
    bool regionApplied = false;
    if (clipIndex >= 0 && sourceTimeSec >= 0.0) {
        for (const LayoutRegionConfig& region : config.layoutRegions) {
            if (region.clipIndex != clipIndex || sourceTimeSec < region.startSec ||
                sourceTimeSec >= region.endSec) {
                continue;
            }
            ResolvedClipLayoutConfig chosen = region.layout;
            if (region.hasFrom && region.transitionSec > 0.0f) {
                const float linear = std::clamp(
                    static_cast<float>((sourceTimeSec - region.transitionStartSec) /
                                       region.transitionSec),
                    0.0f, 1.0f);
                const float progress = linear * linear * (3.0f - 2.0f * linear);
                auto mix = [&](float a, float b) { return a + (b - a) * progress; };
                auto mixRect = [&](const SceneRectF& a, const SceneRectF& b) {
                    return SceneRectF{mix(a.x, b.x), mix(a.y, b.y), mix(a.width, b.width),
                                      mix(a.height, b.height)};
                };
                auto collapse = [](const SceneRectF& r) {
                    return SceneRectF{r.x + r.width * 0.5f, r.y + r.height * 0.5f, 0.0f, 0.0f};
                };
                if (linear < 1.0f) {
                    if (region.from.screenRect && chosen.screenRect) {
                        chosen.screenRect = mixRect(*region.from.screenRect, *chosen.screenRect);
                    } else if (region.from.screenRect && !chosen.screenRect) {
                        chosen.screenRect = region.from.screenRect;
                    }
                    if (region.from.webcamRect && chosen.webcamRect) {
                        chosen.webcamRect = mixRect(*region.from.webcamRect, *chosen.webcamRect);
                    } else if (!region.from.webcamRect && chosen.webcamRect) {
                        chosen.webcamRect = mixRect(collapse(*chosen.webcamRect), *chosen.webcamRect);
                    } else if (region.from.webcamRect && !chosen.webcamRect) {
                        chosen.webcamRect = mixRect(*region.from.webcamRect,
                                                    collapse(*region.from.webcamRect));
                    }
                    const float fromScreenRadius =
                        region.from.screenRadiusFrac >= 0.0f ? region.from.screenRadiusFrac : 0.0f;
                    const float toScreenRadius =
                        chosen.screenRadiusFrac >= 0.0f ? chosen.screenRadiusFrac : 0.0f;
                    chosen.screenRadiusFrac = mix(fromScreenRadius, toScreenRadius);
                    const float fromWebcamRadius =
                        region.from.webcamRadiusFrac >= 0.0f ? region.from.webcamRadiusFrac : 0.0f;
                    const float toWebcamRadius =
                        chosen.webcamRadiusFrac >= 0.0f ? chosen.webcamRadiusFrac : 0.0f;
                    chosen.webcamRadiusFrac = mix(fromWebcamRadius, toWebcamRadius);
                    chosen.webcamShape = "rectangle";
                }
            }
            if (chosen.screenRect) screenRect = chosen.screenRect;
            if (chosen.webcamRect) webcamRect = chosen.webcamRect;
            if (chosen.screenRadiusFrac >= 0.0f) screenRadiusFrac = chosen.screenRadiusFrac;
            if (chosen.webcamRadiusFrac >= 0.0f) webcamRadiusFrac = chosen.webcamRadiusFrac;
            if (!chosen.webcamShape.empty()) webcamShape = chosen.webcamShape;
            regionApplied = true;
            break;
        }
    }
    if (!regionApplied && clipIndex >= 0 &&
        clipIndex < static_cast<int>(config.clipLayouts.size())) {
        if (const auto& clip = config.clipLayouts[clipIndex]) {
            if (clip->screenRect) screenRect = clip->screenRect;
            if (clip->webcamRect) webcamRect = clip->webcamRect;
            if (clip->screenRadiusFrac >= 0.0f) screenRadiusFrac = clip->screenRadiusFrac;
            if (clip->webcamRadiusFrac >= 0.0f) webcamRadiusFrac = clip->webcamRadiusFrac;
            if (!clip->webcamShape.empty()) webcamShape = clip->webcamShape;
        }
    }

    auto presetScreen = [&](const std::string& preset, float out[4]) {
        if (preset == "dual-frame") {
            float v[4] = {0.035f, 0.22f, 0.60f, 0.5625f};
            std::copy(v, v + 4, out);
        } else if (preset == "vertical-stack") {
            float v[4] = {0.13f, 0.04f, 0.74f, 0.52f};
            std::copy(v, v + 4, out);
        } else {
            float v[4] = {0.0f, 0.0f, 1.0f, 1.0f};
            std::copy(v, v + 4, out);
        }
    };
    auto presetWebcam = [&](const std::string& preset, float out[4], bool* on) {
        if (preset == "no-webcam") {
            *on = false;
            return;
        }
        *on = true;
        if (preset == "dual-frame") {
            const float side = 520.0f;
            out[0] = 0.70f;
            out[1] = (h - side) * 0.5f / h;
            out[2] = side / w;
            out[3] = side / h;
        } else if (preset == "vertical-stack") {
            const float side = 360.0f;
            out[0] = 0.5f - (side * 0.5f) / w;
            out[1] = 0.60f;
            out[2] = side / w;
            out[3] = side / h;
        } else {
            const float side = 320.0f;
            out[0] = (w - 40.0f - side) / w;
            out[1] = (h - 40.0f - side) / h;
            out[2] = side / w;
            out[3] = side / h;
        }
    };

    if (screenRect) {
        const SceneRectF& r = *screenRect;
        layout.screenDst[0] = r.x;
        layout.screenDst[1] = r.y;
        layout.screenDst[2] = r.width;
        layout.screenDst[3] = r.height;
    } else {
        presetScreen(config.layoutPreset, layout.screenDst);
    }

    bool webcamOn = true;
    if (webcamRect) {
        const SceneRectF& r = *webcamRect;
        layout.webcamDst[0] = r.x;
        layout.webcamDst[1] = r.y;
        layout.webcamDst[2] = r.width;
        layout.webcamDst[3] = r.height;
    } else {
        presetWebcam(config.layoutPreset, layout.webcamDst, &webcamOn);
    }
    layout.drawWebcam = webcamOn && layout.webcamDst[2] > 1e-4f && layout.webcamDst[3] > 1e-4f;
    layout.webcamMirror = config.webcamMirror;

    const float screenShortSide =
        std::min(layout.screenDst[2] * w, layout.screenDst[3] * h);
    layout.screenRadiusPx = screenRadiusFrac >= 0.0f ? screenRadiusFrac * screenShortSide : 0.0f;
    const float webcamShortSide =
        std::min(layout.webcamDst[2] * w, layout.webcamDst[3] * h);
    float webcamRadius = webcamRadiusFrac >= 0.0f ? webcamRadiusFrac * webcamShortSide
                                                  : webcamShortSide * 0.125f;
    if (webcamShape == "circle") {
        webcamRadius = webcamShortSide * 0.5f;
    } else if (webcamShape == "square" || webcamShape == "rectangle") {
        webcamRadius = 0.0f;
    }
    layout.webcamRadiusPx = webcamRadius;
    if (clipIndex >= 0 && sourceTimeSec >= 0.0 && !config.zoomRegions.empty()) {
        auto spring = [](float v) {
            v = std::clamp(v, 0.0f, 1.0f);
            constexpr float omega = 7.0f;
            const float x = omega * v;
            const float end = 1.0f - (1.0f + omega) * std::exp(-omega);
            return (1.0f - (1.0f + x) * std::exp(-x)) / end;
        };
        const float t = static_cast<float>(sourceTimeSec);
        int best = -1;
        float bestStrength = 0.0f;
        float bestStart = -1e30f;
        for (int i = 0; i < static_cast<int>(config.zoomRegions.size()); ++i) {
            const ZoomRegionConfig& region = config.zoomRegions[i];
            if (region.clipIndex >= 0 && region.clipIndex != clipIndex) continue;
            float strength = 0.0f;
            if (region.underTrim) {
                strength = (t >= region.startSec && t < region.endSec) ? 1.0f : 0.0f;
            } else {
                const float window = 0.6f + 0.55f * std::log(std::max(region.scale, 1.0f));
                if (t >= region.startSec - window && t <= region.endSec + window) {
                    if (t < region.startSec) {
                        strength = spring((t - (region.startSec - window)) / window);
                    } else if (t <= region.endSec) {
                        strength = 1.0f;
                    } else {
                        strength = 1.0f - spring((t - region.endSec) / window);
                    }
                }
            }
            if (strength <= 0.0f) continue;
            const bool better = best < 0 || strength > bestStrength ||
                                (strength == bestStrength && region.startSec > bestStart);
            if (better) {
                best = i;
                bestStrength = strength;
                bestStart = region.startSec;
            }
        }
        if (best >= 0) {
            const ZoomRegionConfig& region = config.zoomRegions[best];
            const float scale = 1.0f + (region.scale - 1.0f) * bestStrength;
            const float sw = 1.0f / std::max(scale, 1.0f);
            const float sh = 1.0f / std::max(scale, 1.0f);
            const float u0 = std::clamp(region.focusX - sw * 0.5f, 0.0f, 1.0f - sw);
            const float v0 = std::clamp(region.focusY - sh * 0.5f, 0.0f, 1.0f - sh);
            layout.zoomSrc[0] = u0;
            layout.zoomSrc[1] = v0;
            layout.zoomSrc[2] = u0 + sw;
            layout.zoomSrc[3] = v0 + sh;
            layout.zoomScale = scale;
            float rot[3] = {0.0f, 0.0f, 0.0f};
            if (region.rotation == "left" || region.rotation == "iso") {
                rot[0] = -12.0f;
                rot[1] = -18.0f;
                rot[2] = -2.0f;
            } else if (region.rotation == "right") {
                rot[0] = -12.0f;
                rot[1] = 18.0f;
                rot[2] = 2.0f;
            }
            for (int i = 0; i < 3; ++i) layout.tiltRot[i] = rot[i] * bestStrength;
            layout.screenTilt = std::fabs(layout.tiltRot[0]) > 0.01f ||
                                std::fabs(layout.tiltRot[1]) > 0.01f ||
                                std::fabs(layout.tiltRot[2]) > 0.01f;
        }
    }
    if (clipIndex >= 0 && clipIndex < static_cast<int>(config.cropByClip.size())) {
        if (const auto& crop = config.cropByClip[clipIndex]) {
            const float u0 = crop->x + layout.zoomSrc[0] * crop->width;
            const float v0 = crop->y + layout.zoomSrc[1] * crop->height;
            const float u1 = crop->x + layout.zoomSrc[2] * crop->width;
            const float v1 = crop->y + layout.zoomSrc[3] * crop->height;
            layout.zoomSrc[0] = u0;
            layout.zoomSrc[1] = v0;
            layout.zoomSrc[2] = u1;
            layout.zoomSrc[3] = v1;
        }
    }
    if (clipIndex >= 0 && clipIndex < static_cast<int>(config.rotationByClip.size()) &&
        config.rotationByClip[clipIndex] == 180) {
        const float u0 = 1.0f - layout.zoomSrc[2];
        const float v0 = 1.0f - layout.zoomSrc[3];
        const float u1 = 1.0f - layout.zoomSrc[0];
        const float v1 = 1.0f - layout.zoomSrc[1];
        layout.zoomSrc[0] = u0;
        layout.zoomSrc[1] = v0;
        layout.zoomSrc[2] = u1;
        layout.zoomSrc[3] = v1;
    }
    if (clipIndex >= 0 && sourceTimeSec >= 0.0) {
        for (const CameraFullscreenRegionConfig& region : config.cameraFullscreenRegions) {
            if (region.clipIndex >= 0 && region.clipIndex != clipIndex) continue;
            const bool beforeOk = region.continuesBefore || sourceTimeSec >= region.startSec;
            const bool afterOk = region.continuesAfter || sourceTimeSec < region.endSec;
            if (!beforeOk || !afterOk) continue;
            layout.screenDst[2] = 0.0f;
            layout.screenDst[3] = 0.0f;
            layout.drawWebcam = true;
            layout.webcamDst[0] = 0.0f;
            layout.webcamDst[1] = 0.0f;
            layout.webcamDst[2] = 1.0f;
            layout.webcamDst[3] = 1.0f;
            layout.webcamRadiusPx = 0.0f;
            break;
        }
    }
    if (clipIndex >= 0 && sourceTimeSec >= 0.0 && !config.annotations.empty()) {
        for (const AnnotationConfig& ann : config.annotations) {
            if (ann.clipIndex >= 0 && ann.clipIndex != clipIndex) continue;
            if (sourceTimeSec < ann.startSec || sourceTimeSec >= ann.endSec) continue;
            layout.annotations.push_back(ann);
        }
        std::stable_sort(layout.annotations.begin(), layout.annotations.end(),
                         [](const AnnotationConfig& a, const AnnotationConfig& b) {
                             return a.zIndex < b.zIndex;
                         });
    }
    return layout;
}

} // namespace windowrec
