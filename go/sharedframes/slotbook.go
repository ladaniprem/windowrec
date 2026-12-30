// Package sharedframes ports the portable part of shared_frames.rs: the slot
// bookkeeping for the preview shared-texture ring. The D3D11 SharedRing itself
// stays in the native layer.
package sharedframes

import (
	"time"

	"windowrec.local/compositor/framegeometry"
)

// RingSlots is the number of ring slots.
const RingSlots uint32 = 8

// LostSlotAfter is how long a held slot may go unreleased before it is reported lost.
const LostSlotAfter = time.Second

// FramePosition is where the view was when it composed a frame.
type FramePosition struct {
	ClipIndex     uint32
	SourceTimeSec float64
}

// SharedFrame is one composed frame placed in a ring slot, as JS receives it.
type SharedFrame struct {
	Gen      uint64
	Slot     uint32
	Handle   uint64
	Width    uint32
	Height   uint32
	Footage  *framegeometry.FootageQuad
	Position FramePosition
}

// Held is a slot taken by JS: the generation it carries and when it was taken.
type Held struct {
	Slot  uint32
	Gen   uint64
	Since time.Time
}

// SlotBook tracks which ring slot is ready and which ones Chromium still holds.
type SlotBook struct {
	ready *SharedFrame
	held  []Held
	next  uint32
}

// Claim picks the slot to write the next frame into. Free slots first, round-robin
// from the last taken slot; otherwise the ready frame's slot (dropped as stale).
// ok=false when Chromium holds every slot.
func (b *SlotBook) Claim(slots uint32) (uint32, bool) {
	var readySlot uint32
	hasReady := b.ready != nil
	if hasReady {
		readySlot = b.ready.Slot
	}
	isHeld := func(slot uint32) bool {
		for _, h := range b.held {
			if h.Slot == slot {
				return true
			}
		}
		return false
	}
	var chosen uint32
	found := false
	for i := uint32(0); i < slots; i++ {
		slot := (b.next + i) % slots
		if !isHeld(slot) && (!hasReady || slot != readySlot) {
			chosen = slot
			found = true
			break
		}
	}
	if !found {
		if hasReady {
			chosen = b.ready.Slot
			b.ready = nil
			found = true
		} else {
			return 0, false
		}
	}
	b.next = (chosen + 1) % slots
	return chosen, true
}

// Lost reports whether the oldest held slot has been held at least LostSlotAfter.
func (b *SlotBook) Lost(now time.Time) bool {
	if len(b.held) == 0 {
		return false
	}
	return now.Sub(b.held[0].Since) >= LostSlotAfter
}

// Publish makes frame the ready frame.
func (b *SlotBook) Publish(frame SharedFrame) {
	f := frame
	b.ready = &f
}

// Take returns the ready frame if newer than sinceGen, marking its slot held until release.
func (b *SlotBook) Take(sinceGen uint64, now time.Time) (*SharedFrame, bool) {
	if b.ready == nil || b.ready.Gen <= sinceGen {
		return nil, false
	}
	frame := *b.ready
	b.ready = nil
	b.held = append(b.held, Held{Slot: frame.Slot, Gen: frame.Gen, Since: now})
	return &frame, true
}

// Release frees the slot/gen pair; a mismatched generation is ignored.
func (b *SlotBook) Release(slot uint32, gen uint64) {
	out := b.held[:0]
	for _, h := range b.held {
		if h.Slot == slot && h.Gen == gen {
			continue
		}
		out = append(out, h)
	}
	b.held = out
}

// ClearReady forgets the ready frame (the view fell back to readback).
func (b *SlotBook) ClearReady() { b.ready = nil }
