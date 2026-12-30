// Package exportprobe ports crates/compositor/src/export_probe.rs: per-stage
// timing probes for exports, enabled by WINDOWREC_EXPORT_PROFILE=1.
//
// Each stage accumulates nanoseconds and a call count; Report prints the
// table to stderr at the end of the pipeline. When disabled, Start reads the
// flag and takes no clock; the returned stop function does nothing.
//
// Stages are measured on the CPU where it calls the stage, not on the GPU
// where it executes. Metal/D3D11 are asynchronous: "compose" only submits,
// and waiting for the whole GPU frame lands in "gpu.wait".
package exportprobe

import (
	"fmt"
	"os"
	"sort"
	"sync/atomic"
	"time"
)

// Stage identifies one timed pipeline stage.
type Stage int

const (
	StageDecodeScreen Stage = iota
	StageDecodeWebcam
	StageCompose
	StageVtGetBuffer
	StageNv12Passes
	StageGpuWait
	StageSendFrame
	StageDrainMux
	StageProgress
	StageFinalize
	StageAudioWait
	StageAudioFinish
	StageMuxTrailer
)

const stageCount = 13

var names = [stageCount]string{
	"decode.screen",
	"decode.webcam",
	"compose.submit",
	"vt.get_buffer",
	"nv12.passes",
	"gpu.wait",
	"enc.send_frame",
	"mux.drain",
	"progress.cb",
	"finalize",
	"audio.wait",
	"audio.finish",
	"mux.trailer",
}

var (
	nanos [stageCount]atomic.Uint64
	count [stageCount]atomic.Uint64
)

// Enabled reports whether profiling is on for this process. Reads the env
// variable directly; it is a cheap lookup and keeps tests independent.
func Enabled() bool {
	v := os.Getenv("WINDOWREC_EXPORT_PROFILE")
	return v == "1" || v == "true"
}

// Start opens a probe on stage. The returned function stops it and records
// the elapsed time; calling it more than once is a no-op.
func Start(stage Stage) func() {
	if !Enabled() {
		return func() {}
	}
	i := int(stage)
	t0 := time.Now()
	return func() {
		elapsed := time.Since(t0).Nanoseconds()
		nanos[i].Add(uint64(elapsed))
		count[i].Add(1)
	}
}

// Report prints the timing table to stderr. wallS is the total wall time of
// the export, which shows what the stages do NOT cover.
func Report(wallS float64, frames uint64) {
	if !Enabled() {
		return
	}
	wall := wallS
	if wall < 1e-9 {
		wall = 1e-9
	}
	var totalNS uint64
	for i := 0; i < stageCount; i++ {
		totalNS += nanos[i].Load()
	}
	fmt.Fprintf(os.Stderr, "[profile] %d frames in %.3f s (%.1f fps)\n",
		frames, wallS, float64(frames)/wall)
	fmt.Fprintf(os.Stderr, "[profile] %-16s %10s %9s %8s %7s\n",
		"stage", "total (s)", "µs/frame", "% wall", "calls")
	rows := make([]int, stageCount)
	for i := range rows {
		rows[i] = i
	}
	sort.Slice(rows, func(a, b int) bool {
		return nanos[rows[a]].Load() > nanos[rows[b]].Load()
	})
	for _, i := range rows {
		ns := nanos[i].Load()
		c := count[i].Load()
		if c == 0 {
			continue
		}
		fmt.Fprintf(os.Stderr, "[profile] %-16s %10.3f %9.1f %7.1f%% %7d\n",
			names[i],
			float64(ns)/1e9,
			float64(ns)/1e3/float64(c),
			100.0*(float64(ns)/1e9)/wall,
			c,
		)
	}
	fmt.Fprintf(os.Stderr, "[profile] %-16s %10.3f %9s %7.1f%%\n",
		"SUM of probes", float64(totalNS)/1e9, "", 100.0*(float64(totalNS)/1e9)/wall)
	fmt.Fprintf(os.Stderr, "[profile] %-16s %10.3f %9s %7.1f%%   <- what the probes do not cover\n",
		"unprobed", wallS-float64(totalNS)/1e9, "", 100.0*(wallS-float64(totalNS)/1e9)/wall)
}

// Reset zeroes all counters. One process may run two exports in a row.
func Reset() {
	for i := 0; i < stageCount; i++ {
		nanos[i].Store(0)
		count[i].Store(0)
	}
}
