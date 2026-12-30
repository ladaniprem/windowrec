package scene

import "encoding/json"

// SceneFrame is the frame drawn around the recording.
type SceneFrame string

const (
	FrameWindow      SceneFrame = "window"
	FrameLaptop      SceneFrame = "laptop"
	FramePhone       SceneFrame = "phone"
	FrameMonitor     SceneFrame = "monitor"
	FrameWindowLight SceneFrame = "window-light"
	FrameWindowDark  SceneFrame = "window-dark"
	FrameNone        SceneFrame = "none"
)

// IsDevice reports whether the frame is a modelled device (mode 17).
func (f SceneFrame) IsDevice() bool {
	return f == FrameLaptop || f == FramePhone || f == FrameMonitor
}

// Resolved maps legacy window-light/window-dark to window.
func (f SceneFrame) Resolved() SceneFrame {
	if f == FrameWindowLight || f == FrameWindowDark {
		return FrameWindow
	}
	return f
}

// ThemeOverride is the theme the frame imposes itself, if any.
func (f SceneFrame) ThemeOverride() (SceneFrameTheme, bool) {
	switch f {
	case FrameWindowLight:
		return ThemeLight, true
	case FrameWindowDark:
		return ThemeDark, true
	}
	return "", false
}

// UnmarshalJSON treats unknown frames as "none".
func (f *SceneFrame) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	switch SceneFrame(s) {
	case FrameWindow, FrameLaptop, FramePhone, FrameMonitor, FrameWindowLight, FrameWindowDark, FrameNone:
		*f = SceneFrame(s)
	default:
		*f = FrameNone
	}
	return nil
}

// SceneFrameTheme is the material of the frame shell and chrome.
type SceneFrameTheme string

const (
	ThemeLight SceneFrameTheme = "light"
	ThemeDark  SceneFrameTheme = "dark"
)

// UnmarshalJSON: serde's #[serde(other)] maps anything except "light" to dark.
func (t *SceneFrameTheme) UnmarshalJSON(raw []byte) error {
	var s string
	_ = json.Unmarshal(raw, &s)
	if s == "light" {
		*t = ThemeLight
	} else {
		*t = ThemeDark
	}
	return nil
}

// WallpaperMotion is the background motion.
type WallpaperMotion string

const (
	MotionDrift  WallpaperMotion = "drift"
	MotionAurora WallpaperMotion = "aurora"
	MotionWaves  WallpaperMotion = "waves"
	MotionNone   WallpaperMotion = "none"
)

// UnmarshalJSON maps unknown motions to none.
func (m *WallpaperMotion) UnmarshalJSON(raw []byte) error {
	var s string
	_ = json.Unmarshal(raw, &s)
	switch WallpaperMotion(s) {
	case MotionDrift, MotionAurora, MotionWaves:
		*m = WallpaperMotion(s)
	default:
		*m = MotionNone
	}
	return nil
}

// SceneBackground is the background behind the screen (tagged by kind).
type SceneBackground struct {
	Kind     string          `json:"kind"`
	Color    string          `json:"color"`
	AngleDeg float32         `json:"angleDeg"`
	Stops    []string        `json:"stops"`
	Offsets  []float32       `json:"offsets"`
	Motion   WallpaperMotion `json:"motion"`
	Path     string          `json:"path"`
}

// SceneEffects holds frame effects (padding, blur, shadow, roundness, motion blur, frame).
type SceneEffects struct {
	Padding       float32         `json:"padding"`
	Blur          float32         `json:"blur"`
	Shadow        float32         `json:"shadow"`
	WebcamShadow  *float32        `json:"webcamShadow"`
	RoundnessFrac float32         `json:"roundnessFrac"`
	MotionBlur    float32         `json:"motionBlur"`
	Frame         SceneFrame      `json:"frame"`
	FrameTheme    SceneFrameTheme `json:"frameTheme"`
	DepthOfField  bool            `json:"depthOfField"`
}

// UnmarshalJSON handles the legacy boolean blur switch (true -> 0.5) and
// default depthOfField=true.
func (e *SceneEffects) UnmarshalJSON(raw []byte) error {
	type alias SceneEffects
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawFields); err != nil {
		return err
	}
	blurRaw, hasBlur := rawFields["blur"]
	delete(rawFields, "blur")
	rest, err := json.Marshal(rawFields)
	if err != nil {
		return err
	}
	tmp := alias{DepthOfField: true, Frame: FrameNone, FrameTheme: ThemeLight}
	if err := json.Unmarshal(rest, &tmp); err != nil {
		return err
	}
	*e = SceneEffects(tmp)
	if hasBlur {
		var on bool
		if err := json.Unmarshal(blurRaw, &on); err == nil {
			if on {
				e.Blur = 0.5
			} else {
				e.Blur = 0
			}
		} else if err := json.Unmarshal(blurRaw, &e.Blur); err != nil {
			return err
		}
	}
	if e.Blur < 0 {
		e.Blur = 0
	}
	if e.Blur > 1 {
		e.Blur = 1
	}
	return nil
}

// SceneAnnotation is a timeline annotation (times in clip source seconds).
type SceneAnnotation struct {
	ID        string                 `json:"id"`
	ClipIndex *int                   `json:"clipIndex"`
	StartSec  float64                `json:"startSec"`
	EndSec    float64                `json:"endSec"`
	Kind      string                 `json:"kind"`
	Space     *string                `json:"space"`
	X         float32                `json:"x"`
	Y         float32                `json:"y"`
	W         float32                `json:"w"`
	H         float32                `json:"h"`
	ZIndex    int32                  `json:"zIndex"`
	Text      *SceneAnnotationText   `json:"text"`
	ImagePath *string                `json:"imagePath"`
	Figure    *SceneAnnotationFigure `json:"figure"`
	Blur      *SceneAnnotationBlur   `json:"blur"`
}

// AnchorRect returns the box x/y/w/h and font_size_rel measure against.
func (a SceneAnnotation) AnchorRect(screenDst [4]float32) [4]float32 {
	if a.InFrameSpace() {
		return [4]float32{0, 0, 1, 1}
	}
	return screenDst
}

// InFrameSpace is true for an entry measured on the output frame.
func (a SceneAnnotation) InFrameSpace() bool {
	return a.Space != nil && *a.Space == "frame"
}

// SceneAnnotationText is a text annotation payload.
type SceneAnnotationText struct {
	Content         string  `json:"content"`
	Color           string  `json:"color"`
	BackgroundColor string  `json:"backgroundColor"`
	FontSizeRel     float32 `json:"fontSizeRel"`
	FontFamily      string  `json:"fontFamily"`
	FontWeight      string  `json:"fontWeight"`
	FontStyle       string  `json:"fontStyle"`
	TextDecoration  string  `json:"textDecoration"`
	TextAlign       string  `json:"textAlign"`
	VerticalAlign   *string `json:"verticalAlign"`
	Animation       *string `json:"animation"`
}

// SceneAnnotationFigure is an arrow/figure annotation.
type SceneAnnotationFigure struct {
	Direction   string  `json:"direction"`
	Color       string  `json:"color"`
	StrokeWidth float32 `json:"strokeWidth"`
}

// SceneAnnotationBlur is a privacy blur annotation.
type SceneAnnotationBlur struct {
	Style          string                 `json:"style"`
	Shape          string                 `json:"shape"`
	Color          string                 `json:"color"`
	Intensity      float32                `json:"intensity"`
	BlockSize      float32                `json:"blockSize"`
	FreehandPoints []SceneAnnotationPoint `json:"freehandPoints"`
}

// SceneAnnotationPoint is a freehand blur point.
type SceneAnnotationPoint struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

// SceneCursor is the cursor render settings.
type SceneCursor struct {
	Show          bool                         `json:"show"`
	AutoHide      bool                         `json:"autoHide"`
	Size          float32                      `json:"size"`
	Smoothing     float32                      `json:"smoothing"`
	MotionBlur    float32                      `json:"motionBlur"`
	ClickBounce   float32                      `json:"clickBounce"`
	Model3d       bool                         `json:"model3d"`
	ClickImpact   bool                         `json:"clickImpact"`
	ClipToBounds  bool                         `json:"clipToBounds"`
	Theme         string                       `json:"theme"`
	CursorSprites map[string]SceneCursorSprite `json:"cursorSprites"`
}

// SceneCursorSprite is a cursor image plus hotspot.
type SceneCursorSprite struct {
	Path     string  `json:"path"`
	HotspotX float32 `json:"hotspotX"`
	HotspotY float32 `json:"hotspotY"`
	Sculpt   *string `json:"sculpt"`
	Glass    *string `json:"glass"`
}

// SceneAudio is audio finishing (linear gain).
type SceneAudio struct {
	GainDB float32 `json:"gainDb"`
}

// SceneAudioTrackKind distinguishes music beds from voiceovers.
type SceneAudioTrackKind string

const (
	TrackMusic     SceneAudioTrackKind = "music"
	TrackVoiceover SceneAudioTrackKind = "voiceover"
)

// SceneAudioTrack is one imported audio track mixed over the programme.
type SceneAudioTrack struct {
	Path         string              `json:"path"`
	StartSec     float64             `json:"startSec"`
	GainDB       float32             `json:"gainDb"`
	TrimStartSec float64             `json:"trimStartSec"`
	TrimEndSec   *float64            `json:"trimEndSec"`
	FadeInSec    float64             `json:"fadeInSec"`
	FadeOutSec   float64             `json:"fadeOutSec"`
	Kind         SceneAudioTrackKind `json:"kind"`
}

// SceneClickHit is one click to be heard.
type SceneClickHit struct {
	TimeSec float64 `json:"timeSec"`
	Gain    float32 `json:"gain"`
	Release bool    `json:"release"`
}

// SceneClickSound is the "mouse clicks" toggle payload.
type SceneClickSound struct {
	DownPath string          `json:"downPath"`
	UpPath   string          `json:"upPath"`
	Hits     []SceneClickHit `json:"hits"`
}

// SceneOutput is the output format.
type SceneOutput struct {
	Width  uint32   `json:"width"`
	Height uint32   `json:"height"`
	FPS    *float64 `json:"fps"`
}

// SceneWebcamEffect is the webcam background effect mode + parameters.
type SceneWebcamEffect struct {
	Mode          string           `json:"mode"`
	BlurIntensity float32          `json:"blurIntensity"`
	Background    *SceneBackground `json:"background"`
	ModelPath     *string          `json:"modelPath"`
}

// ShaderCode is the value passed in fx.z: 0 none, 1 cutout, 2 blur, 3 custom.
func (e SceneWebcamEffect) ShaderCode() float32 {
	switch e.Mode {
	case "transparent":
		return 1
	case "blur":
		return 2
	case "custom":
		return 3
	default:
		return 0
	}
}
