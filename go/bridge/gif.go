package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"

	gifpkg "windowrec.local/compositor/gif"
)

type gifSession struct {
	file           *os.File
	path           string
	writer         *gifpkg.GifWriter
	encoder        *gifpkg.FrameEncoder
	width          uint32
	height         uint32
	fps            uint32
	dither         bool
	canvas         []byte
	paletteRGB     []byte
	paletteAt      uint64
	frameIndex     uint64
	totalDelayCS   uint64
	hold           *gifpkg.DelayHold
	started        time.Time
}

var (
	gifMu       sync.Mutex
	gifNextID   int = 1
	gifSessions       = map[int]*gifSession{}
	gifLastErr        = ""
)

func setGifErr(err error) {
	if err == nil {
		gifLastErr = ""
		return
	}
	gifLastErr = err.Error()
}

func closeGifSessionLocked(id int, remove bool) {
	s, ok := gifSessions[id]
	if !ok {
		return
	}
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}
	if remove {
		_ = os.Remove(s.path)
	}
	delete(gifSessions, id)
}

//export WindowrecGifStart
func WindowrecGifStart(outPath *C.char, width C.int, height C.int, fps C.int, loopCount C.int,
	dither C.int) C.int {
	gifMu.Lock()
	defer gifMu.Unlock()
	if outPath == nil {
		setGifErr(errors.New("gif: output path is required"))
		return 0
	}
	w, h, f := uint32(width), uint32(height), uint32(fps)
	if w == 0 || h == 0 {
		setGifErr(errors.New("gif: dimensions must be > 0"))
		return 0
	}
	if f < 1 {
		f = 1
	}
	path := C.GoString(outPath)
	file, err := os.Create(path)
	if err != nil {
		setGifErr(err)
		return 0
	}
	gw, err := gifpkg.NewGifWriter(file, uint16(w), uint16(h))
	if err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		setGifErr(err)
		return 0
	}
	if err := gw.WriteHeader(); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		setGifErr(err)
		return 0
	}
	var loop *uint16
	if loopCount > 0 {
		v := uint16(loopCount)
		if v > 65535 {
			v = 65535
		}
		loop = &v
	}
	if repeats, ok := gifpkg.NetscapeRepeats(loop); ok {
		if err := gw.WriteNetscapeLoop(repeats); err != nil {
			_ = file.Close()
			_ = os.Remove(path)
			setGifErr(err)
			return 0
		}
	}
	id := gifNextID
	gifNextID++
	gifSessions[id] = &gifSession{
		file:       file,
		path:       path,
		writer:     gw,
		encoder:    gifpkg.NewFrameEncoder(w, h, dither != 0),
		width:      w,
		height:     h,
		fps:        f,
		dither:     dither != 0,
		paletteRGB: make([]byte, gifpkg.PaletteColors*3),
		hold:       &gifpkg.DelayHold{},
		started:    time.Now(),
	}
	setGifErr(nil)
	return C.int(id)
}

func gifAddFrameLocked(s *gifSession, rgba []byte) error {
	want := int(s.width) * int(s.height) * 4
	if len(rgba) != want {
		return fmt.Errorf("gif: frame %d has %d bytes, want %d", s.frameIndex, len(rgba), want)
	}
	tile := 1
	if s.dither {
		tile = gifpkg.DitherTile
	}
	var change *gifpkg.Change
	if s.canvas != nil {
		change = gifpkg.TakeChange(s.canvas, rgba, s.width, s.height, tile)
	}
	moved := 0
	var redrawRect *gifpkg.Rect
	var draw []bool
	if change != nil {
		moved = change.Moved
		r := change.Rect
		redrawRect = &r
		draw = change.Draw
	}
	if s.canvas == nil || s.frameIndex-s.paletteAt >= gifpkg.PaletteRequantizeEvery ||
		moved*2 >= int(s.width*s.height) {
		s.paletteAt = s.frameIndex
		palette := gifpkg.BuildPalette(rgba)
		if s.canvas == nil || !bytes.Equal(palette, s.paletteRGB) {
			s.paletteRGB = palette
			if s.canvas != nil {
				copy(s.canvas, rgba)
			} else {
				s.canvas = append([]byte{}, rgba...)
			}
			r := gifpkg.FullRect(s.width, s.height)
			redrawRect = &r
			draw = nil
		}
	}
	var image *gifpkg.EncodedImage
	if redrawRect != nil {
		job := gifpkg.FrameJob{
			Index:      s.frameIndex,
			RGBA:       rgba,
			Rect:       *redrawRect,
			Draw:       draw,
			PaletteRGB: s.paletteRGB,
		}
		frame := s.encoder.Encode(job)
		image = frame.Image
	}
	delayCS := gifpkg.FrameDelayCS(s.frameIndex, s.fps)
	s.totalDelayCS += uint64(delayCS)
	if old := s.hold.Push(image, delayCS); old != nil {
		if err := s.writer.WriteFrame(old.Image, old.DelayCS); err != nil {
			return err
		}
	}
	s.frameIndex++
	return nil
}

//export WindowrecGifAddFrame
func WindowrecGifAddFrame(id C.int, rgba *C.uchar, length C.int) C.int {
	gifMu.Lock()
	defer gifMu.Unlock()
	s, ok := gifSessions[int(id)]
	if !ok {
		setGifErr(errors.New("gif: unknown session"))
		return 1
	}
	if rgba == nil || length <= 0 {
		setGifErr(errors.New("gif: empty frame"))
		return 1
	}
	pixels := C.GoBytes(unsafe.Pointer(rgba), length)
	if err := gifAddFrameLocked(s, pixels); err != nil {
		setGifErr(err)
		return 1
	}
	setGifErr(nil)
	return 0
}

//export WindowrecGifFinish
func WindowrecGifFinish(id C.int, outFrames *C.ulonglong, outBytes *C.ulonglong) C.int {
	gifMu.Lock()
	defer gifMu.Unlock()
	s, ok := gifSessions[int(id)]
	if !ok {
		setGifErr(errors.New("gif: unknown session"))
		return 1
	}
	if old := s.hold.Finish(); old != nil {
		if err := s.writer.WriteFrame(old.Image, old.DelayCS); err != nil {
			setGifErr(err)
			closeGifSessionLocked(int(id), true)
			return 1
		}
	}
	if err := s.writer.Finish(); err != nil {
		setGifErr(err)
		closeGifSessionLocked(int(id), true)
		return 1
	}
	if err := s.file.Sync(); err != nil {
		setGifErr(err)
		closeGifSessionLocked(int(id), true)
		return 1
	}
	frames := s.frameIndex
	_ = s.file.Close()
	s.file = nil
	var fileBytes uint64
	if info, err := os.Stat(s.path); err == nil {
		fileBytes = uint64(info.Size())
	}
	if outFrames != nil {
		*outFrames = C.ulonglong(frames)
	}
	if outBytes != nil {
		*outBytes = C.ulonglong(fileBytes)
	}
	delete(gifSessions, int(id))
	setGifErr(nil)
	return 0
}

//export WindowrecGifAbort
func WindowrecGifAbort(id C.int) {
	gifMu.Lock()
	defer gifMu.Unlock()
	closeGifSessionLocked(int(id), true)
}

//export WindowrecGifLastError
func WindowrecGifLastError() *C.char {
	gifMu.Lock()
	defer gifMu.Unlock()
	if gifLastErr == "" {
		return nil
	}
	return C.CString(gifLastErr)
}
