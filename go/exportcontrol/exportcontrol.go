// Package exportcontrol ports the pure parts of
// crates/compositor/src/export_control.rs: cooperative export cancellation and
// staged (atomic) publication of a completed output, plus the validated-MP4
// publication wrapper. The FFmpeg frame decoding itself stays native.
package exportcontrol

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
)

const (
	stateRunning    uint32 = 0
	stateCancelled  uint32 = 1
	stateCommitting uint32 = 2
)

// ErrCancelled is returned when an export was cancelled before publication.
var ErrCancelled = errors.New("export cancelled")

// ExportControl tracks the lifecycle of one export: running, cancelled, or
// committing. A copy shares the same state (pointer to atomic).
type ExportControl struct {
	state *atomic.Uint32
}

// New returns a fresh running control.
func New() ExportControl {
	return ExportControl{state: &atomic.Uint32{}}
}

// IsZero reports whether the control was never initialized with New.
func (c ExportControl) IsZero() bool { return c.state == nil }

func (c ExportControl) load() uint32 { return c.state.Load() }

// Cancel requests cancellation. False means publication has already won the
// race. Repeated cancellation of the same pending job is harmless.
func (c ExportControl) Cancel() bool {
	switch c.state.CompareAndSwap(stateRunning, stateCancelled) {
	case true:
		return true
	default:
		return c.state.Load() == stateCancelled
	}
}

// Check returns ErrCancelled when the export was cancelled.
func (c ExportControl) Check() error {
	if c.state.Load() == stateCancelled {
		return ErrCancelled
	}
	return nil
}

func (c ExportControl) beginCommit() error {
	if c.state.CompareAndSwap(stateRunning, stateCommitting) {
		return nil
	}
	if c.state.Load() == stateCancelled {
		return ErrCancelled
	}
	return errors.New("export control has already been used")
}

var nextOutput atomic.Uint64

func tempName(dir, ext string, nonce uint64) string {
	extDot := ""
	if ext != "" {
		extDot = "." + ext
	}
	return filepath.Join(dir, fmt.Sprintf(".windowrec-%s-%d-%d.partial%s", ext, os.Getpid(), nonce, extDot))
}

// WithStagedOutput keeps the destination intact until rendering and flushing
// have succeeded. render owns the open file so it is closed before
// rename/cleanup on Windows. The staged name ends with the target's extension,
// which is what ffmpeg picks the container from.
func WithStagedOutput[T any](
	target string,
	control ExportControl,
	render func(file *os.File, staged string) (T, error),
) (T, error) {
	var zero T
	if err := control.Check(); err != nil {
		return zero, err
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return zero, err
	}
	ext := filepath.Ext(target)
	if len(ext) > 0 {
		ext = ext[1:]
	}

	var stagedPath string
	var file *os.File
	for {
		nonce := nextOutput.Add(1)
		candidate := tempName(parent, ext, nonce)
		f, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			if os.IsExist(err) {
				continue
			}
			return zero, fmt.Errorf("creating temporary export output: %w", err)
		}
		stagedPath, file = candidate, f
		break
	}

	published := false
	cleanup := func() error {
		if published {
			return nil
		}
		if err := os.Remove(stagedPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("could not remove partial export %s: %w", stagedPath, err)
		}
		return nil
	}

	stats, err := render(file, stagedPath)
	_ = file.Close()
	if err == nil {
		err = control.beginCommit()
	}
	if err == nil {
		keepPermissionsOf(target, stagedPath)
		if renameErr := os.Rename(stagedPath, target); renameErr != nil {
			err = fmt.Errorf("publishing completed export output: %w", renameErr)
		} else {
			published = true
		}
	}
	if err != nil {
		if cleanupErr := cleanup(); cleanupErr != nil {
			// A failed cleanup is an error, even if cancellation caused it.
			return zero, cleanupErr
		}
		return zero, err
	}
	return stats, nil
}

// WithValidatedMP4Output renders, validates the staged file through validate,
// then publishes atomically. A cancelled export is rejected before validation
// and publication; validation failures preserve any existing destination.
func WithValidatedMP4Output[T any](
	target string,
	control ExportControl,
	render func(file *os.File, staged string) (T, error),
	validate func(staged string) error,
) (T, error) {
	var zero T
	return WithStagedOutput(target, control, func(file *os.File, staged string) (T, error) {
		stats, err := render(file, staged)
		_ = file.Close()
		if err != nil {
			return zero, err
		}
		if err := control.Check(); err != nil {
			return zero, err
		}
		if validate != nil {
			if err := validate(staged); err != nil {
				return zero, fmt.Errorf("validating exported video: %w", err)
			}
		} else {
			return zero, fmt.Errorf("validating exported video: no validator supplied")
		}
		return stats, nil
	})
}
