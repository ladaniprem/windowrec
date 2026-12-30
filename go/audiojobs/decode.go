package audiojobs

import (
	"errors"

	"windowrec.local/compositor/audio"
	"windowrec.local/compositor/exportcontrol"
	"windowrec.local/compositor/regions"
)

// DecodeClipAudioFunc decodes the kept clip window (native FFmpeg in production).
// ok=false means no decodable stream.
type DecodeClipAudioFunc func(path string, sourceStartSec, sourceEndSec float64, control exportcontrol.ExportControl) (PlanarPcm audio.PlanarPcm, ok bool, err error)

// LoudnessGainFunc measures the whole file's loudness gain (native FFmpeg in production).
type LoudnessGainFunc func(path string, control exportcontrol.ExportControl) (float32, error)

// ClipAudioConfig is the clip body's decode/loudness dependencies.
type ClipAudioConfig struct {
	Decode   DecodeClipAudioFunc
	Loudness LoudnessGainFunc
}

// DecodeAndStretchClipAudio decodes the clip's kept window, stretches it over its
// speed segments, and applies whole-file loudness normalisation. Returns ok=false
// (silent clip) on cancel, missing stream, decode failure, or loudness failure.
func DecodeAndStretchClipAudio(
	clipIndex int,
	screenPath string,
	sourceStartSec, sourceEndSec float64,
	speedSegments []regions.SpeedSegment,
	outFPS float64,
	control exportcontrol.ExportControl,
	cfg ClipAudioConfig,
) (audio.PlanarPcm, bool) {
	_ = clipIndex
	if control.Check() != nil {
		return nil, false
	}
	if cfg.Decode == nil {
		return nil, false
	}
	pcm, ok, err := cfg.Decode(screenPath, sourceStartSec, sourceEndSec, control)
	if err != nil {
		if errors.Is(err, exportcontrol.ErrCancelled) {
			return nil, false
		}
		return nil, false
	}
	if !ok {
		return nil, false
	}
	if control.Check() != nil {
		return nil, false
	}
	pcm = audio.ConformOwnedClipPCM(pcm, speedSegments, outFPS)
	if control.Check() != nil {
		return nil, false
	}
	if cfg.Loudness == nil {
		return nil, false
	}
	gainDB, err := cfg.Loudness(screenPath, control)
	if err != nil {
		return nil, false
	}
	audio.ApplyGainDB(&pcm, gainDB)
	return pcm, true
}
