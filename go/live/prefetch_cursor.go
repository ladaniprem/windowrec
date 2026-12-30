package live

import (
	"errors"
	"os"
	"time"

	"windowrec.local/compositor/cursor"
)

// PrefetchedCursor is cursor telemetry read ahead with its file stamp so a rewrite
// invalidates it.
type PrefetchedCursor struct {
	stamp fileStamp
	track *cursor.CursorTrack
}

type fileStamp struct {
	mod  time.Time
	size int64
}

func cursorFileStamp(path string) (fileStamp, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, false
	}
	mod := st.ModTime()
	if mod.IsZero() {
		return fileStamp{}, false
	}
	return fileStamp{mod: mod, size: st.Size()}, true
}

// LoadPrefetchedCursor reads the cursor sidecar ahead of time.
func LoadPrefetchedCursor(path string) (*PrefetchedCursor, bool) {
	// Take the stamp before reading so a rewrite during the read invalidates it.
	stamp, ok := cursorFileStamp(path)
	if !ok {
		return nil, false
	}
	tr, err := cursor.Load(path, 0, 24*3600)
	if err != nil {
		return nil, false
	}
	return &PrefetchedCursor{stamp: stamp, track: tr}, true
}

// PrefetchedCursorForAdvance uses the prefetched track when the file stamp is unchanged,
// otherwise reloads; unreadable rewrites keep previous valid telemetry, missing files give nil.
func PrefetchedCursorForAdvance(prefetched *PrefetchedCursor, path string, turned bool, previous *cursor.CursorTrack) *cursor.CursorTrack {
	if prefetched != nil {
		if st, ok := cursorFileStamp(path); ok && st == prefetched.stamp {
			return OrientedCursor(prefetched.track, turned)
		}
	}
	tr, err := cursor.Load(path, 0, 24*3600)
	if err == nil {
		return OrientedCursor(tr, turned)
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if previous != nil {
		return previous
	}
	if prefetched != nil {
		return OrientedCursor(prefetched.track, turned)
	}
	return nil
}
