package audio

import (
	"math"

	"windowrec.local/compositor/regions"
	"windowrec.local/compositor/scene"
)

// AlignedTrack is one decoded track positioned in source time.
type AlignedTrack struct {
	OriginSec float64
	PCM       PlanarPcm
}

// MixAlignedTracks mixes tracks over a target sample count; no clipping happens here.
func MixAlignedTracks(tracks []AlignedTrack, sourceStartSec float64, targetSamples int) PlanarPcm {
	mixed := make(PlanarPcm, OutputChannels)
	for c := range mixed {
		mixed[c] = make([]float32, targetSamples)
	}
	for _, tr := range tracks {
		relStart := int64(math.Round((sourceStartSec - tr.OriginSec) * float64(OutputSampleRate)))
		srcStart, dstStart := 0, 0
		if relStart >= 0 {
			srcStart = int(relStart)
		} else {
			dstStart = int(-relStart)
		}
		for channel := 0; channel < OutputChannels; channel++ {
			if channel >= len(tr.PCM) {
				continue
			}
			decoded := tr.PCM[channel]
			if srcStart >= len(decoded) || dstStart >= targetSamples {
				continue
			}
			count := minInt(len(decoded)-srcStart, targetSamples-dstStart)
			for offset := 0; offset < count; offset++ {
				mixed[channel][dstStart+offset] += decoded[srcStart+offset]
			}
		}
	}
	return mixed
}

// ConformOwnedClipPCM keeps the decoded allocation when the source span and its
// output grid already agree, otherwise stretches by speed.
func ConformOwnedClipPCM(pcm PlanarPcm, speedSegments []regions.SpeedSegment, outputFPS float64) PlanarPcm {
	if len(speedSegments) == 1 {
		seg := speedSegments[0]
		rate := float64(OutputSampleRate)
		input := int(math.Round((seg.EndSec - seg.StartSec) * rate))
		output := int(math.Round(float64(seg.FrameCount) / outputFPS * rate))
		kept := minInt(input, len(pcm[0]))
		if absInt(kept-output) <= 1 {
			for c := range pcm {
				pcm[c] = pcm[c][:kept]
				if len(pcm[c]) < output {
					grown := make([]float32, output)
					copy(grown, pcm[c])
					pcm[c] = grown
				} else {
					pcm[c] = pcm[c][:output]
				}
			}
			return pcm
		}
	}
	return StretchClipPCMBySpeed(pcm, speedSegments, outputFPS)
}

// StretchClipPCMBySpeed splits the PCM with the same spans and frame quantization
// as the video.
func StretchClipPCMBySpeed(pcm PlanarPcm, speedSegments []regions.SpeedSegment, outputFPS float64) PlanarPcm {
	totalSource := 0
	if len(pcm) > 0 {
		totalSource = len(pcm[0])
	}
	sourceCursor := 0
	chunks := make([]PlanarPcm, 0, len(speedSegments))
	rate := float64(OutputSampleRate)
	for _, seg := range speedSegments {
		inputSamples := maxInt(int(math.Round(math.Max((seg.EndSec-seg.StartSec)*rate, 0))), 0)
		inputStart := sourceCursor
		inputEnd := minInt(inputStart+inputSamples, totalSource)
		sourceCursor = inputStart + inputSamples
		outputSamples := maxInt(int(math.Round(math.Max(float64(seg.FrameCount)/outputFPS*rate, 0))), 0)
		if inputEnd <= inputStart {
			zeros := make(PlanarPcm, OutputChannels)
			for c := range zeros {
				zeros[c] = make([]float32, outputSamples)
			}
			chunks = append(chunks, zeros)
			continue
		}
		slice := make(PlanarPcm, OutputChannels)
		for c := 0; c < OutputChannels; c++ {
			if c < len(pcm) && inputEnd <= len(pcm[c]) {
				slice[c] = append([]float32{}, pcm[c][inputStart:inputEnd]...)
			} else {
				slice[c] = make([]float32, maxInt(inputEnd-inputStart, 0))
			}
		}
		chunks = append(chunks, StretchPCMToLength(slice, outputSamples))
	}
	output := newPlanarPCMChannels(OutputChannels)
	for _, chunk := range chunks {
		for c := 0; c < OutputChannels; c++ {
			output[c] = append(output[c], chunk[c]...)
		}
	}
	return output
}

// AudioConcatSegmentPlan is one clip's slot in the assembled programme.
type AudioConcatSegmentPlan struct {
	StartSample int
	SampleCount int
	Silence     bool
}

// AudioConcatPlan is the concatenation layout of the programme.
type AudioConcatPlan struct {
	TotalSamples int
	Segments     []AudioConcatSegmentPlan
}

// BuildAudioConcatPlan lays out clip audio offsets by summing rounded per-clip
// lengths, never from a cumulative duration.
func BuildAudioConcatPlan(outputFrameCounts []uint64, hasAudio []bool, outputFPS float64) AudioConcatPlan {
	cursor := 0
	segments := make([]AudioConcatSegmentPlan, 0, len(outputFrameCounts))
	for index, frameCount := range outputFrameCounts {
		sampleCount := 0
		if outputFPS > 0 {
			sampleCount = maxInt(int(math.Round(float64(frameCount)/outputFPS*float64(OutputSampleRate))), 0)
		}
		silent := true
		if index < len(hasAudio) {
			silent = !hasAudio[index]
		}
		segments = append(segments, AudioConcatSegmentPlan{
			StartSample: cursor,
			SampleCount: sampleCount,
			Silence:     silent,
		})
		cursor += sampleCount
	}
	return AudioConcatPlan{TotalSamples: cursor, Segments: segments}
}

// AssembleOwnedPCM reuses the clip allocation when a single segment covers the
// whole programme.
func AssembleOwnedPCM(clips []*PlanarPcm, plan AudioConcatPlan) PlanarPcm {
	if len(plan.Segments) == 1 {
		seg := plan.Segments[0]
		if !seg.Silence && seg.StartSample == 0 && seg.SampleCount == plan.TotalSamples && len(clips) == 1 && clips[0] != nil {
			pcm := *clips[0]
			clips[0] = nil
			for len(pcm) < OutputChannels {
				pcm = append(pcm, nil)
			}
			out := make(PlanarPcm, OutputChannels)
			for c := 0; c < OutputChannels; c++ {
				plane := make([]float32, plan.TotalSamples)
				copy(plane, pcm[c])
				out[c] = plane
			}
			return out
		}
	}
	return AssembleConcatenatedPCM(clips, plan)
}

// AssembleConcatenatedPCM lays out clip PCM and crossfades junctions.
func AssembleConcatenatedPCM(clipPCM []*PlanarPcm, plan AudioConcatPlan) PlanarPcm {
	output := make(PlanarPcm, OutputChannels)
	for c := range output {
		output[c] = make([]float32, plan.TotalSamples)
	}
	for index, segment := range plan.Segments {
		if segment.SampleCount == 0 || segment.Silence || index >= len(clipPCM) || clipPCM[index] == nil {
			continue
		}
		pcm := clipPCM[index]
		for channel := 0; channel < OutputChannels; channel++ {
			if channel >= len(*pcm) {
				continue
			}
			source := (*pcm)[channel]
			count := minInt(segment.SampleCount, len(source))
			copy(output[channel][segment.StartSample:segment.StartSample+count], source[:count])
		}
	}
	for i := 0; i+1 < len(plan.Segments); i++ {
		current := plan.Segments[i]
		next := plan.Segments[i+1]
		fade := BoundaryFadeSamples
		fade = minInt(fade, current.SampleCount/2)
		fade = minInt(fade, next.SampleCount/2)
		if fade == 0 {
			continue
		}
		tailStart := current.StartSample + current.SampleCount - fade
		for channel := 0; channel < OutputChannels; channel++ {
			for k := 0; k < fade; k++ {
				phase := float32(k) / float32(fade) * float32(math.Pi) * 0.5
				output[channel][tailStart+k] *= float32(math.Cos(float64(phase)))
				output[channel][next.StartSample+k] *= float32(math.Sin(float64(phase)))
			}
		}
	}
	return output
}

// OverlayClickHits places click hits on the programme using decoded down/up PCM.
func OverlayClickHits(programme *PlanarPcm, down, up PlanarPcm, hits []scene.SceneClickHit) {
	for _, hit := range hits {
		offset := int(math.Round(math.Max(hit.TimeSec, 0) * float64(OutputSampleRate)))
		gain := clampF(hit.Gain, 0, 4)
		source := down
		if hit.Release {
			source = up
		}
		OverlayTrackPCM(programme, source, offset, gain, 0, 0, 0, nil)
	}
}
