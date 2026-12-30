package audio

import "windowrec.local/compositor/scene"

// ClickHitWindowSec is how much of a click sample is decoded.
const ClickHitWindowSec = 1.0

// MixClickHits sums the take's click hits over the assembled programme. decode
// wraps the native decoder (decode_clip_audio(path, 0, ClickHitWindowSec)).
func MixClickHits(programme PlanarPcm, clicks *scene.SceneClickSound, decode func(path string, startSec, endSec float64) (PlanarPcm, bool)) PlanarPcm {
	if clicks == nil || len(clicks.Hits) == 0 || clicks.DownPath == "" || clicks.UpPath == "" {
		return programme
	}
	if len(programme) == 0 || len(programme[0]) == 0 {
		return programme
	}
	if decode == nil {
		return programme
	}
	down, okDown := decode(clicks.DownPath, 0, ClickHitWindowSec)
	up, okUp := decode(clicks.UpPath, 0, ClickHitWindowSec)
	if !okDown || !okUp || len(down) == 0 || len(up) == 0 {
		return programme
	}
	OverlayClickHits(&programme, down, up, clicks.Hits)
	return programme
}
