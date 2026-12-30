// Package scene ports the data model and helpers of
// crates/compositor/src/scene.rs. This first slice covers the clip and region
// types and the cursor-chain / cursor-break logic; full serde coverage (all
// remaining Scene fields) lands in later passes.
package scene

import (
	"encoding/json"
	"math"
	"sort"
)

// SceneClip is one timeline clip (screen+webcam files + source window).
type SceneClip struct {
	ScreenPath      string  `json:"screenPath"`
	WebcamPath      string  `json:"webcamPath"`
	SourceStartSec  float64 `json:"sourceStartSec"`
	SourceEndSec    float64 `json:"sourceEndSec"`
	WebcamOffsetSec float64 `json:"webcamOffsetSec"`
	HasAudio        bool    `json:"hasAudio"`
}

// SceneCrop is a rect in 0..1 fractions.
type SceneCrop struct {
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
}

// SceneZoomRegion is a timeline zoom region (times in seconds).
type SceneZoomRegion struct {
	ID         string  `json:"id"`
	ClipIndex  *int    `json:"clipIndex"`
	StartSec   float64 `json:"startSec"`
	EndSec     float64 `json:"endSec"`
	Scale      float32 `json:"scale"`
	FocusX     float32 `json:"focusX"`
	FocusY     float32 `json:"focusY"`
	FocusMode  *string `json:"focusMode"`
	Rotation   *string `json:"rotation"`
	UnderTrim  bool    `json:"underTrim"`
	HideCursor bool    `json:"hideCursor"`
}

// SceneSpeedRegion is a speed region addressed by clip source time.
type SceneSpeedRegion struct {
	ClipIndex *int    `json:"clipIndex"`
	StartSec  float64 `json:"startSec"`
	EndSec    float64 `json:"endSec"`
	Speed     float64 `json:"speed"`
}

// SceneCameraFullscreenRegion is a Full Camera window.
type SceneCameraFullscreenRegion struct {
	ClipIndex       *int    `json:"clipIndex"`
	StartSec        float64 `json:"startSec"`
	EndSec          float64 `json:"endSec"`
	ContinuesBefore bool    `json:"continuesBefore"`
	ContinuesAfter  bool    `json:"continuesAfter"`
}

// Scene is the compositor's scene payload (partial: fields needed by the
// migrated CPU modules).
type Scene struct {
	Clips                   []SceneClip                   `json:"clips"`
	Layout                  SceneLayout                   `json:"layout"`
	Effects                 SceneEffects                  `json:"effects"`
	Background              SceneBackground               `json:"background"`
	ZoomRegions             []SceneZoomRegion             `json:"zoomRegions"`
	Annotations             []SceneAnnotation             `json:"annotations"`
	LayoutRegions           []SceneLayoutRegion           `json:"layoutRegions"`
	SpeedRegions            []SceneSpeedRegion            `json:"speedRegions"`
	CameraFullscreenRegions []SceneCameraFullscreenRegion `json:"cameraFullscreenRegions"`
	Cursor                  SceneCursor                   `json:"cursor"`
	Audio                   SceneAudio                    `json:"audio"`
	AudioTracks             []SceneAudioTrack             `json:"audioTracks"`
	ClickSound              SceneClickSound               `json:"clickSound"`
	CropByClip              []*SceneCrop                  `json:"cropByClip"`
	RotationByClip          []uint16                      `json:"rotationByClip"`
	WebcamEffect            *SceneWebcamEffect            `json:"webcamEffect"`
	ShaderEffects           []SceneShaderEffect           `json:"shaderEffects"`
	Output                  SceneOutput                   `json:"output"`
	ActiveClipIndex         int                           `json:"-"`
}

// CursorBreaks is what Scene.CursorBreaks returns: the break sets a cursor
// track needs, which one the clip reads, and the chain's source window.
type CursorBreaks struct {
	Sets   [][]float32
	Active int
	Window [2]float32
}

// ActiveSet returns the breaks the clip's track is smoothed with.
func (c CursorBreaks) ActiveSet() []float32 {
	if c.Active < 0 || c.Active >= len(c.Sets) {
		return nil
	}
	return c.Sets[c.Active]
}

// FromJSON parses a scene payload produced by buildSceneDescription.
func FromJSON(raw []byte) (*Scene, error) {
	var s Scene
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// continuesPreviousClip reports whether clip index goes on exactly where the
// previous clip stopped, on the same file: a split with nothing removed.
func (s *Scene) continuesPreviousClip(index int) bool {
	if index <= 0 || index >= len(s.Clips) {
		return false
	}
	prev, clip := s.Clips[index-1], s.Clips[index]
	return prev.ScreenPath == clip.ScreenPath &&
		math.Abs(prev.SourceEndSec-clip.SourceStartSec) < 1e-3
}

// CursorChainStart returns the first clip of the chain clipIndex belongs to: the
// run of clips that play one unbroken stretch of one file.
func (s *Scene) CursorChainStart(clipIndex int) (int, bool) {
	if clipIndex < 0 || clipIndex >= len(s.Clips) {
		return 0, false
	}
	start := clipIndex
	for s.continuesPreviousClip(start) {
		start--
	}
	return start, true
}

// CursorBreakForClip returns where the cursor spring restarts: the source start
// of its chain, and nothing else.
func (s *Scene) CursorBreakForClip(clipIndex int) (float32, bool) {
	start, ok := s.CursorChainStart(clipIndex)
	if !ok {
		return 0, false
	}
	return float32(s.Clips[start].SourceStartSec), true
}

type chain struct {
	first      int
	start, end float64
}

// cursorChains lists every chain of the timeline as its first clip and the
// source window it plays, in timeline order.
func (s *Scene) cursorChains() []chain {
	var chains []chain
	for i, clip := range s.Clips {
		if n := len(chains); n > 0 && s.continuesPreviousClip(i) {
			chains[n-1].end = clip.SourceEndSec
		} else {
			chains = append(chains, chain{first: i, start: clip.SourceStartSec, end: clip.SourceEndSec})
		}
	}
	return chains
}

// sameCursorTrack reports whether clips a and b read one cursor track: same
// file, turned the same way.
func (s *Scene) sameCursorTrack(a, b int) bool {
	turned := func(i int) bool { return i < len(s.RotationByClip) && s.RotationByClip[i] == 180 }
	return s.Clips[a].ScreenPath == s.Clips[b].ScreenPath && turned(a) == turned(b)
}

// CursorBreaks computes the smoothed cursor tracks the chains on clipIndex's
// track need, and the one it reads.
func (s *Scene) CursorBreaks(clipIndex int) (CursorBreaks, bool) {
	const eps = 1e-6
	if clipIndex < 0 || clipIndex >= len(s.Clips) {
		return CursorBreaks{}, false
	}
	chains := s.cursorChains()
	mine := -1
	for k := len(chains) - 1; k >= 0; k-- {
		if chains[k].first <= clipIndex {
			mine = k
			break
		}
	}
	if mine < 0 {
		return CursorBreaks{}, false
	}
	inside := func(t float64, span [2]float64) bool {
		return t > span[0]+eps && t < span[1]-eps
	}
	var groups [][][2]float64
	active := 0
	for k, c := range chains {
		if !s.sameCursorTrack(c.first, chains[mine].first) {
			continue
		}
		span := [2]float64{c.start, c.end}
		group := -1
		for gi, g := range groups {
			fits := true
			for _, other := range g {
				if inside(other[0], span) || inside(span[0], other) {
					fits = false
					break
				}
			}
			if fits {
				group = gi
				break
			}
		}
		if group < 0 {
			groups = append(groups, nil)
			group = len(groups) - 1
		}
		groups[group] = append(groups[group], span)
		if k == mine {
			active = group
		}
	}
	sets := make([][]float32, len(groups))
	for i, g := range groups {
		br := make([]float32, len(g))
		for j, sp := range g {
			br[j] = float32(sp[0])
		}
		sort.Slice(br, func(a, b int) bool { return br[a] < br[b] })
		uniq := br[:0]
		for _, v := range br {
			if len(uniq) == 0 || uniq[len(uniq)-1] != v {
				uniq = append(uniq, v)
			}
		}
		sets[i] = uniq
	}
	mc := chains[mine]
	return CursorBreaks{
		Sets:   sets,
		Active: active,
		Window: [2]float32{float32(mc.start), float32(mc.end)},
	}, true
}
