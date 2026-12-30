package live

import (
	"sync/atomic"

	"windowrec.local/compositor/cursor"
)

// SmoothedCursorKey identifies a smoothed cursor variant.
type SmoothedCursorKey struct {
	Track     string
	Smoothing float32
	Breaks    []float32
}

func (k SmoothedCursorKey) equal(o SmoothedCursorKey) bool {
	if k.Track != o.Track || k.Smoothing != o.Smoothing || len(k.Breaks) != len(o.Breaks) {
		return false
	}
	for i := range k.Breaks {
		if k.Breaks[i] != o.Breaks[i] {
			return false
		}
	}
	return true
}

func cloneKey(k SmoothedCursorKey) SmoothedCursorKey {
	k.Breaks = append([]float32{}, k.Breaks...)
	return k
}

type smoothingJob struct {
	free      bool
	gen       uint64
	key       SmoothedCursorKey
	raw       *cursor.CursorTrack
	freedList []*cursor.CursorTrack
}

type smoothingBuilt struct {
	gen   uint64
	key   SmoothedCursorKey
	track *cursor.CursorTrack
}

// SmoothingWorker is the background thread that smooths tracks the scene needs.
type SmoothingWorker struct {
	requests   chan smoothingJob
	built      chan smoothingBuilt
	generation *atomic.Uint64
	alive      chan struct{}
}

func newSmoothingWorker() *SmoothingWorker {
	w := &SmoothingWorker{
		requests:   make(chan smoothingJob, 2),
		built:      make(chan smoothingBuilt, 64),
		generation: &atomic.Uint64{},
		alive:      make(chan struct{}),
	}
	go func() {
		defer close(w.alive)
		for job := range w.requests {
			if job.free {
				continue
			}
			var tr *cursor.CursorTrack
			if job.gen == w.generation.Load() {
				tr = job.raw.SmoothedWithBreaks(job.key.Smoothing, job.key.Breaks)
				if job.gen != w.generation.Load() {
					tr = nil
				}
			}
			w.built <- smoothingBuilt{gen: job.gen, key: job.key, track: tr}
		}
	}()
	return w
}

// trySend reports (sent, disconnected).
func (w *SmoothingWorker) trySend(job smoothingJob) (bool, bool) {
	if w.alive != nil {
		select {
		case <-w.alive:
			return false, true
		default:
		}
	}
	select {
	case w.requests <- job:
		return true, false
	default:
		return false, false
	}
}

type smoothedEntry struct {
	key   SmoothedCursorKey
	track *cursor.CursorTrack
}

type smoothedWanted struct {
	track     string
	smoothing float32
	sets      [][]float32
}

func setsEqual(a, b [][]float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

const smoothingGridBudget = 64 * 1024 * 1024

// SmoothedCursors is the per-file smoothed cursor cache, with optional ahead-of-time
// builds on the smoothing worker.
type SmoothedCursors struct {
	entries   []smoothedEntry
	wanted    *smoothedWanted
	installed *SmoothedCursorKey
	awaited   *SmoothedCursorKey
	worker    *SmoothingWorker
	pending   []smoothingPending
	deferred  *SmoothedCursorKey
}

type smoothingPending struct {
	gen uint64
	key SmoothedCursorKey
}

// NewSmoothedCursors creates an empty cache.
func NewSmoothedCursors() *SmoothedCursors { return &SmoothedCursors{} }

func (c *SmoothedCursors) isWanted(key SmoothedCursorKey) bool {
	if c.wanted == nil || c.wanted.track != key.Track || c.wanted.smoothing != key.Smoothing {
		return false
	}
	for _, set := range c.wanted.sets {
		if len(set) == len(key.Breaks) {
			eq := true
			for i := range set {
				if set[i] != key.Breaks[i] {
					eq = false
					break
				}
			}
			if eq {
				return true
			}
		}
	}
	return false
}

func (c *SmoothedCursors) find(key SmoothedCursorKey) *cursor.CursorTrack {
	for i := range c.entries {
		if c.entries[i].key.equal(key) {
			return c.entries[i].track
		}
	}
	return nil
}

func (c *SmoothedCursors) free(tracks []*cursor.CursorTrack) {
	if len(tracks) == 0 || c.worker == nil {
		return
	}
	c.worker.trySend(smoothingJob{free: true, freedList: tracks})
}

func (c *SmoothedCursors) prune() {
	kept := make([]smoothedEntry, 0, len(c.entries))
	var gone []*cursor.CursorTrack
	for _, e := range c.entries {
		if c.isWanted(e.key) || (c.installed != nil && c.installed.equal(e.key)) {
			kept = append(kept, e)
		} else {
			gone = append(gone, e.track)
		}
	}
	c.entries = kept
	c.free(gone)
}

func (c *SmoothedCursors) setInstalled(key SmoothedCursorKey) {
	replacedObsolete := c.installed != nil && !c.installed.equal(key) && !c.isWanted(*c.installed)
	k := cloneKey(key)
	c.installed = &k
	if replacedObsolete {
		c.prune()
	}
}

// Drain consumes what the worker built, discarding stale/superseded results.
func (c *SmoothedCursors) Drain() {
	w := c.worker
	if w == nil {
		return
	}
	current := w.generation.Load()
	var unused []*cursor.CursorTrack
	for {
		select {
		case res, ok := <-w.built:
			if !ok {
				c.free(unused)
				return
			}
			kept := c.pending[:0]
			for _, p := range c.pending {
				if p.gen != res.gen || !p.key.equal(res.key) {
					kept = append(kept, p)
				}
			}
			c.pending = kept
			if res.track == nil {
				continue
			}
			if res.gen == current && c.isWanted(res.key) && c.find(res.key) == nil {
				c.entries = append(c.entries, smoothedEntry{key: cloneKey(res.key), track: res.track})
			} else {
				unused = append(unused, res.track)
			}
		default:
			c.free(unused)
			return
		}
	}
}

// Invalidate bumps the worker generation and drops all wanted/installed state.
func (c *SmoothedCursors) Invalidate() {
	if c.worker != nil {
		c.worker.generation.Add(1)
	}
	c.wanted = nil
	c.deferred = nil
	c.installed = nil
	c.awaited = nil
	c.prune()
}

func (c *SmoothedCursors) isPending(key SmoothedCursorKey) bool {
	if c.worker == nil {
		return false
	}
	gen := c.worker.generation.Load()
	for _, p := range c.pending {
		if p.gen == gen && p.key.equal(key) {
			return true
		}
	}
	return false
}

// Prebuild keeps the active variant and, when its grid fits the budget, the next distinct
// variant. The installed stand-in can survive until its replacement arrives.
func (c *SmoothedCursors) Prebuild(raw *cursor.CursorTrack, track string, smoothing float32, sets [][]float32) {
	limited := sets
	if len(limited) > 2 {
		limited = limited[:2]
	}
	if len(limited) == 2 {
		total := 0
		for _, b := range limited {
			total += raw.SmoothingGridBytes(smoothing, len(b))
		}
		if total > smoothingGridBudget {
			limited = limited[:1]
		}
	}
	if c.wanted == nil || c.wanted.track != track || c.wanted.smoothing != smoothing || !setsEqual(c.wanted.sets, limited) {
		setsCopy := make([][]float32, len(limited))
		for i, b := range limited {
			setsCopy[i] = append([]float32{}, b...)
		}
		c.wanted = &smoothedWanted{track: track, smoothing: smoothing, sets: setsCopy}
		c.prune()
	}
	c.Drain()
	c.deferred = nil
	if c.worker == nil {
		c.worker = newSmoothingWorker()
	}
	worker := c.worker
	if worker == nil {
		return
	}
	gen := worker.generation.Load()
	for priority, breaks := range limited {
		matches := func(key SmoothedCursorKey) bool {
			if key.Track != track || key.Smoothing != smoothing || len(key.Breaks) != len(breaks) {
				return false
			}
			for i := range breaks {
				if key.Breaks[i] != breaks[i] {
					return false
				}
			}
			return true
		}
		exists := false
		for i := range c.entries {
			if matches(c.entries[i].key) {
				exists = true
				break
			}
		}
		if !exists {
			for _, p := range c.pending {
				if p.gen == gen && matches(p.key) {
					exists = true
					break
				}
			}
		}
		if exists {
			continue
		}
		key := SmoothedCursorKey{Track: track, Smoothing: smoothing, Breaks: append([]float32{}, breaks...)}
		if len(c.pending) >= 2 {
			if priority == 0 {
				k := cloneKey(key)
				c.deferred = &k
			}
			break
		}
		sent, disconnected := worker.trySend(smoothingJob{gen: gen, key: key, raw: raw})
		if sent {
			c.pending = append(c.pending, smoothingPending{gen: gen, key: key})
			continue
		}
		if disconnected {
			c.worker = nil
			c.pending = nil
			break
		}
		if priority == 0 {
			k := cloneKey(key)
			c.deferred = &k
			continue
		}
		break
	}
}

// Smoothed returns raw smoothed with breaks; while the worker builds it, a serving or
// installed track may stand in.
func (c *SmoothedCursors) Smoothed(raw *cursor.CursorTrack, track string, smoothing float32, breaks []float32, window [2]float32, allowEditStandIn bool) *cursor.CursorTrack {
	c.Drain()
	key := SmoothedCursorKey{Track: track, Smoothing: smoothing, Breaks: append([]float32{}, breaks...)}
	c.awaited = nil
	if found := c.find(key); found != nil {
		c.setInstalled(key)
		return found
	}
	if c.isPending(key) || (c.deferred != nil && c.deferred.equal(key)) {
		same := func(k SmoothedCursorKey) bool {
			return k.Track == key.Track && k.Smoothing == key.Smoothing
		}
		var standIn *smoothedEntry
		for i := range c.entries {
			if same(c.entries[i].key) && Serves(c.entries[i].key.Breaks, window[0], window[1]) {
				standIn = &c.entries[i]
				break
			}
		}
		if standIn == nil && allowEditStandIn {
			for i := range c.entries {
				if same(c.entries[i].key) && c.installed != nil && c.installed.equal(c.entries[i].key) {
					standIn = &c.entries[i]
					break
				}
			}
		}
		if standIn != nil {
			installedKey := cloneKey(standIn.key)
			found := standIn.track
			c.setInstalled(installedKey)
			aw := cloneKey(key)
			c.awaited = &aw
			return found
		}
	}
	built := raw.SmoothedWithBreaks(smoothing, breaks)
	c.entries = append(c.entries, smoothedEntry{key: key, track: built})
	inst := cloneKey(key)
	c.installed = &inst
	c.prune()
	return built
}

// Upgrade returns the track a stand-in was shown for once the worker built it.
func (c *SmoothedCursors) Upgrade() *cursor.CursorTrack {
	if c.awaited == nil {
		return nil
	}
	c.Drain()
	found := c.find(*c.awaited)
	if found == nil {
		return nil
	}
	c.installed = c.awaited
	c.awaited = nil
	c.prune()
	return found
}
