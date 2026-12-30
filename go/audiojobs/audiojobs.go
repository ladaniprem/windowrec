// Package audiojobs ports the scheduler part of
// crates/compositor/src/audio_jobs.rs: ClipAudioJobs runs indexed jobs with a
// bounded number of in-flight workers and returns results in clip order.
//
// The FFmpeg decode/stretch body (decode_and_stretch_clip_audio) belongs to the
// native FFmpeg layer; callers pass their decoder as the job function.
package audiojobs

import (
	"fmt"
	"sync"

	"windowrec.local/compositor/exportcontrol"
)

// MaxInflightAudioJobs caps concurrent jobs: one clip per thread would decode
// hundreds of tracks at once on a long timeline; four covers decoding a clip
// while the next one renders.
const MaxInflightAudioJobs = 4

type inflightJob[T any] struct {
	index int
	done  chan T
}

// ClipAudioJobs collects results of indexed jobs, bounding simultaneous work.
type ClipAudioJobs[T any] struct {
	mu       sync.Mutex
	inflight []inflightJob[T]
	results  []*T
	control  *exportcontrol.ExportControl
}

// New creates a job collector for clipCount clips.
func New[T any](clipCount int) *ClipAudioJobs[T] {
	return &ClipAudioJobs[T]{results: make([]*T, clipCount)}
}

// WithControl is New plus an ExportControl cancelled automatically if the
// collection is aborted (Close) before IntoResults, e.g. on a render error.
func WithControl[T any](clipCount int, control exportcontrol.ExportControl) *ClipAudioJobs[T] {
	return &ClipAudioJobs[T]{results: make([]*T, clipCount), control: &control}
}

// Spawn launches job for clipIndex. If the cap is reached, waits for the oldest
// in-flight job first — it has had the most time to finish. The returned bool
// reports whether the job completed normally (a panicking job is skipped and
// the clip stays silent).
func (j *ClipAudioJobs[T]) Spawn(clipIndex int, job func() T) {
	j.mu.Lock()
	if uint(len(j.inflight)) >= MaxInflightAudioJobs {
		j.collectOldestLocked()
	}
	ch := make(chan T, 1)
	j.inflight = append(j.inflight, inflightJob[T]{index: clipIndex, done: ch})
	j.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Printf("[pipeline] warning: audio job of clip #%d panicked; keeping silence\n", clipIndex)
			}
			close(ch)
		}()
		ch <- job()
	}()
}

// collectOldestLocked pops the oldest job and waits for its value or panic.
func (j *ClipAudioJobs[T]) collectOldestLocked() {
	if len(j.inflight) == 0 {
		return
	}
	job := j.inflight[0]
	j.inflight = j.inflight[1:]
	value, ok := <-job.done
	if ok && job.index >= 0 && job.index < len(j.results) {
		v := value
		j.results[job.index] = &v
	}
}

// IntoResults waits for all remaining jobs and returns results indexed by clip
// (nil = no job or the job failed).
func (j *ClipAudioJobs[T]) IntoResults() []*T {
	j.mu.Lock()
	defer j.mu.Unlock()
	for len(j.inflight) > 0 {
		j.collectOldestLocked()
	}
	return j.results
}

// Close aborts the collection: it cancels the shared ExportControl when jobs
// are still in flight and joins every remaining job. Mirrors the Rust Drop.
func (j *ClipAudioJobs[T]) Close() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.inflight) > 0 && j.control != nil {
		j.control.Cancel()
	}
	for len(j.inflight) > 0 {
		job := j.inflight[0]
		j.inflight = j.inflight[1:]
		_, _ = <-job.done
	}
}
