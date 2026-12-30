package sharedframes

import (
	"testing"
	"time"
)

func sharedFrame(gen uint64, slot uint32) SharedFrame {
	return SharedFrame{Gen: gen, Slot: slot, Width: 2, Height: 2}
}

func allHeld(now time.Time) *SlotBook {
	book := &SlotBook{}
	for slot := uint32(0); slot < RingSlots; slot++ {
		book.Publish(sharedFrame(uint64(slot)+1, slot))
		if _, ok := book.Take(uint64(slot), now); !ok {
			panic("take failed")
		}
	}
	return book
}

func TestClaimsFreeSlotBeforeReadyOne(t *testing.T) {
	now := time.Now()
	book := &SlotBook{}
	book.Publish(sharedFrame(1, 0))
	slot, ok := book.Claim(RingSlots)
	if !ok || slot != 1 {
		t.Errorf("claim = %v ok=%v, want 1", slot, ok)
	}
	got, ok := book.Take(0, now)
	if !ok || *got != sharedFrame(1, 0) {
		t.Errorf("ready frame must be untouched: %+v ok=%v", got, ok)
	}
}

func TestReleasedSlotWaitsItsTurn(t *testing.T) {
	now := time.Now()
	book := &SlotBook{}
	previousSlot := uint32(0)
	havePrev := false
	for gen := uint64(1); gen <= 3; gen++ {
		slot, ok := book.Claim(RingSlots)
		if !ok {
			t.Fatalf("claim gen %d failed", gen)
		}
		book.Publish(sharedFrame(gen, slot))
		book.Take(gen-1, now)
		if havePrev {
			book.Release(previousSlot, gen-1)
		}
		previousSlot = slot
		havePrev = true
	}
	if slot, ok := book.Claim(RingSlots); !ok || slot != 3 {
		t.Errorf("next slot = %v ok=%v, want 3", slot, ok)
	}
}

func TestTakenSlotNeverWrittenUntilReleased(t *testing.T) {
	now := time.Now()
	book := allHeld(now)
	if _, ok := book.Claim(RingSlots); ok {
		t.Error("all held must fail claim")
	}
	book.Release(2, 3)
	if slot, ok := book.Claim(RingSlots); !ok || slot != 2 {
		t.Errorf("released slot claim = %v ok=%v, want 2", slot, ok)
	}
}

func TestUntakenReadySlotIsReclaimedWhenFull(t *testing.T) {
	now := time.Now()
	book := &SlotBook{}
	for slot := uint32(0); slot < RingSlots-1; slot++ {
		book.Publish(sharedFrame(uint64(slot)+1, slot))
		book.Take(uint64(slot), now)
	}
	last := RingSlots - 1
	book.Publish(sharedFrame(uint64(RingSlots)+1, last))
	if slot, ok := book.Claim(RingSlots); !ok || slot != last {
		t.Errorf("reclaim ready slot = %v ok=%v want %v", slot, ok, last)
	}
	if _, ok := book.Take(0, now); ok {
		t.Error("reclaimed ready frame must be dropped")
	}
}

func TestTakeOnlyNewerGenerations(t *testing.T) {
	now := time.Now()
	book := &SlotBook{}
	book.Publish(sharedFrame(5, 1))
	if _, ok := book.Take(5, now); ok {
		t.Error("same generation must not be taken")
	}
	if got, ok := book.Take(4, now); !ok || got.Gen != 5 || got.Slot != 1 {
		t.Errorf("newer frame = %+v ok=%v", got, ok)
	}
	if _, ok := book.Take(0, now); ok {
		t.Error("already taken frame must be gone")
	}
}

func TestReleaseOnlyFreesNamedGeneration(t *testing.T) {
	now := time.Now()
	book := &SlotBook{}
	book.Publish(sharedFrame(1, 0))
	book.Take(0, now)
	book.Release(3, 1)
	book.Release(0, 7)
	if _, ok := book.Claim(1); ok {
		t.Error("neither slot 3 nor generation 7 was held")
	}
	book.Release(0, 1)
	if slot, ok := book.Claim(1); !ok || slot != 0 {
		t.Errorf("released slot claim = %v ok=%v want 0", slot, ok)
	}
}

func TestLostSlotReportedButNeverRewritten(t *testing.T) {
	start := time.Now()
	book := allHeld(start)
	if book.Lost(start.Add(LostSlotAfter / 2)) {
		t.Error("half timeout must not be lost")
	}
	if !book.Lost(start.Add(LostSlotAfter)) {
		t.Error("timeout must be lost")
	}
	if _, ok := book.Claim(RingSlots); ok {
		t.Error("lost slot must not be rewritten")
	}
	book.Release(0, 1)
	if slot, ok := book.Claim(RingSlots); !ok || slot != 0 {
		t.Errorf("released lost slot = %v ok=%v want 0", slot, ok)
	}
}
