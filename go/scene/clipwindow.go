package scene

// ForClipWindow returns a copy of the scene limited to the active clip's regions.
// clipIndex is the authoritative identity; absent region clipIndex falls back to
// source-window overlap for older payloads.
func (s *Scene) ForClipWindow(clipIndex int, sourceStartSec, sourceEndSec float64) *Scene {
	belongs := func(regionClipIndex *int, startSec, endSec float64) bool {
		overlaps := endSec > sourceStartSec && startSec < sourceEndSec
		if regionClipIndex != nil {
			return *regionClipIndex == clipIndex
		}
		return overlaps
	}
	out := *s
	out.Clips = append([]SceneClip{}, s.Clips...)
	out.CropByClip = append([]*SceneCrop{}, s.CropByClip...)
	out.RotationByClip = append([]uint16{}, s.RotationByClip...)
	out.ZoomRegions = filterSlice(s.ZoomRegions, func(r SceneZoomRegion) bool {
		return belongs(r.ClipIndex, r.StartSec, r.EndSec)
	})
	out.SpeedRegions = filterSlice(s.SpeedRegions, func(r SceneSpeedRegion) bool {
		return belongs(r.ClipIndex, r.StartSec, r.EndSec)
	})
	out.CameraFullscreenRegions = filterSlice(s.CameraFullscreenRegions, func(r SceneCameraFullscreenRegion) bool {
		return belongs(r.ClipIndex, r.StartSec, r.EndSec)
	})
	out.LayoutRegions = filterSlice(s.LayoutRegions, func(r SceneLayoutRegion) bool {
		idx := r.ClipIndex
		return belongs(&idx, float64(r.StartSec), float64(r.EndSec))
	})
	out.Annotations = filterSlice(s.Annotations, func(a SceneAnnotation) bool {
		return belongs(a.ClipIndex, a.StartSec, a.EndSec)
	})
	out.ShaderEffects = filterSlice(s.ShaderEffects, func(e SceneShaderEffect) bool {
		return belongs(e.ClipIndex, e.StartSec, e.EndSec)
	})
	out.Layout = s.Layout
	if len(s.Layout.LayoutByClip) > 0 && clipIndex >= 0 && clipIndex < len(s.Layout.LayoutByClip) {
		if l := s.Layout.LayoutByClip[clipIndex]; l != nil {
			out.Layout.ScreenRect = &l.ScreenRect
			out.Layout.WebcamRect = l.WebcamRect
			out.Layout.ScreenRadiusFrac = l.ScreenRadiusFrac
			out.Layout.WebcamRadiusFrac = l.WebcamRadiusFrac
			out.Layout.ScreenCover = l.ScreenCover
			if l.WebcamShape != nil {
				out.Layout.WebcamShape = *l.WebcamShape
			}
		}
	}
	out.ActiveClipIndex = clipIndex
	return &out
}

func filterSlice[T any](in []T, keep func(T) bool) []T {
	out := make([]T, 0, len(in))
	for _, v := range in {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}
