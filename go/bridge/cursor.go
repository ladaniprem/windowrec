package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"os"
	"sync"
	"time"

	cursorpkg "windowrec.local/compositor/cursor"
)

type cursorCacheEntry struct {
	track *cursorpkg.CursorTrack
	stamp time.Time
	size  int64
	ok    bool
}

var (
	cursorMu    sync.Mutex
	cursorCache = map[string]cursorCacheEntry{}
)

//export WindowrecCursorSample
func WindowrecCursorSample(path *C.char, t C.double, autoHide C.int, outX *C.double,
	outY *C.double, outOpacity *C.double) C.int {
	if path == nil {
		return 0
	}
	key := C.GoString(path)
	if key == "" {
		return 0
	}
	timeSec := float32(t)
	cursorMu.Lock()
	entry, found := cursorCache[key]
	if !found || entry.stamp.IsZero() {
		info, err := os.Stat(key)
		if err != nil {
			cursorMu.Unlock()
			return 0
		}
		track, loadErr := cursorpkg.Load(key, 0.0, 24.0*3600.0)
		entry = cursorCacheEntry{track: track, stamp: info.ModTime(), size: info.Size(), ok: loadErr == nil}
		cursorCache[key] = entry
	}
	cursorMu.Unlock()
	if !entry.ok || entry.track == nil {
		return 0
	}
	if !entry.track.VisibleAt(timeSec) {
		return 0
	}
	x, y, ok := entry.track.At(timeSec)
	if !ok {
		return 0
	}
	opacity := entry.track.OpacityAt(timeSec, autoHide != 0)
	if opacity <= 0 {
		return 0
	}
	if outX != nil {
		*outX = C.double(x)
	}
	if outY != nil {
		*outY = C.double(y)
	}
	if outOpacity != nil {
		*outOpacity = C.double(opacity)
	}
	return 1
}
