package audio

import (
	"math"

	"windowrec.local/compositor/scene"
)

// TrimDecodedWindow keeps pcm[start:start+len] on every channel in place. false when
// a channel is shorter than the requested end.
func TrimDecodedWindow(pcm *PlanarPcm, start, length int) bool {
	end := start + length
	if start > int(^uint(0)>>1)-length { // saturating add guard
		end = int(^uint(0) >> 1)
	}
	for _, plane := range *pcm {
		if len(plane) < end {
			return false
		}
	}
	for c := range *pcm {
		plane := (*pcm)[c]
		if start != 0 {
			copy(plane, plane[start:end])
		}
		(*pcm)[c] = plane[:length]
	}
	return true
}

// ExternalTrackWindow is the pre-decode placement of an imported though track: offset
// samples, trimmed window capped to the room left in the programme, and the track's
// own full length (before the cap) for fades.
func ExternalTrackWindow(programmeLen int, track scene.SceneAudioTrack) (offset int, trimStart, trimEnd float64, fullLen int, ok bool) {
	offset = int(math.Round(math.Max(track.StartSec, 0) * float64(OutputSampleRate)))
	if offset >= programmeLen {
		return 0, 0, 0, 0, false
	}
	trimStart = math.Max(track.TrimStartSec, 0)
	if track.TrimEndSec == nil {
		return 0, 0, 0, 0, false
	}
	remainingSec := float64(programmeLen-offset) / float64(OutputSampleRate)
	trimEnd = math.Min(*track.TrimEndSec, trimStart+remainingSec)
	fullLen = int(math.Max(*track.TrimEndSec-trimStart, 0) * float64(OutputSampleRate))
	if trimEnd <= trimStart {
		return 0, 0, 0, 0, false
	}
	return offset, trimStart, trimEnd, fullLen, true
}

// ExternalTrackGain is the linear gain for a track: clamped gain_db [-60..12] plus the
// loudness normalisation dB (voiceover only).
func ExternalTrackGain(track scene.SceneAudioTrack, normalisationDB float32) float32 {
	return float32(math.Pow(10, float64(clampF(track.GainDB, -60, 12)+normalisationDB)/20))
}

// DecodeClipAudioFunc decodes one audio window (native FFmpeg layer in production).
type DecodeClipAudioFunc func(path string, startSec, endSec float64) (PlanarPcm, bool)

// MixExternalTracks mixes imported tracks over an assembled programme. Voiceovers go
// first (they are part of what music ducks under), then music beds under the duck curve.
// loudness may be nil (0 dB normalisation).
func MixExternalTracks(programme PlanarPcm, tracks []scene.SceneAudioTrack, decode DecodeClipAudioFunc, loudness func(path string) float32) PlanarPcm {
	if len(programme) == 0 || len(programme[0]) == 0 {
		return programme
	}
	var voice, music []scene.SceneAudioTrack
	for _, t := range tracks {
		if t.Kind == scene.TrackVoiceover {
			voice = append(voice, t)
		} else {
			music = append(music, t)
		}
	}
	for _, t := range voice {
		overlayExternalTrack(&programme, t, nil, decode, loudness)
	}
	if len(music) > 0 {
		duck := DuckCurve(programme)
		for _, t := range music {
			overlayExternalTrack(&programme, t, duck, decode, loudness)
		}
	}
	return programme
}

func overlayExternalTrack(programme *PlanarPcm, track scene.SceneAudioTrack, duck []float32, decode DecodeClipAudioFunc, loudness func(path string) float32) {
	programmeLen := 0
	if len(*programme) > 0 {
		programmeLen = len((*programme)[0])
	}
	offset, trimStart, trimEnd, fullLen, ok := ExternalTrackWindow(programmeLen, track)
	if !ok {
		return
	}
	decoded, ok := decode(track.Path, trimStart, trimEnd)
	if !ok {
		return
	}
	var norm float32
	if track.Kind == scene.TrackVoiceover && loudness != nil {
		norm = loudness(track.Path)
	}
	gain := ExternalTrackGain(track, norm)
	OverlayTrackPCM(programme, decoded, offset, gain, math.Max(track.FadeInSec, 0), math.Max(track.FadeOutSec, 0), fullLen, duck)
}
