package runtime

import (
	"errors"
	"io/fs"
	"math"
	"runtime"
	"strings"
	"unicode"
)

func (thread *Thread) nativeResult(status, result string) {
	self := thread.Self
	if slot := self.StatusSlot - 1; slot >= 0 && slot < len(self.Vars) {
		self.Vars[slot] = Str(status)
	}
	if slot := self.ResultSlot - 1; slot >= 0 && slot < len(self.Vars) {
		self.Vars[slot] = Str(result)
	}
}

func (thread *Thread) NativePlatform() {
	if thread.isController() {
		thread.nativeResult("ok", runtime.GOOS+"/"+runtime.GOARCH)
	}
}

func (thread *Thread) NativeTitle(value Value) {
	if !thread.isController() {
		return
	}
	title := value.String()
	switch {
	case thread.World.OnTitle == nil:
		thread.nativeResult("unsupported", "")
	case len(title) > 512 || strings.IndexFunc(title, unicode.IsControl) != -1:
		thread.nativeResult("invalid", "")
	default:
		thread.World.OnTitle(title)
		thread.nativeResult("ok", "")
	}
}

func (thread *Thread) NativeWindow(width, height Value) {
	if !thread.isController() {
		return
	}
	wide, high := math.Round(width.Number()), math.Round(height.Number())
	switch {
	case thread.World.OnWindow == nil:
		thread.nativeResult("unsupported", "")
	case wide < 160 || wide > 4096 || high < 120 || high > 4096:
		thread.nativeResult("invalid", "")
	default:
		thread.World.OnWindow(int(wide), int(high))
		thread.nativeResult("ok", "")
	}
}

func (thread *Thread) NativeFullscreen(enabled bool) {
	if !thread.isController() {
		return
	}
	if thread.World.OnFullscreen == nil {
		thread.nativeResult("unsupported", "")
		return
	}
	thread.World.OnFullscreen(enabled)
	thread.nativeResult("ok", "")
}

func (thread *Thread) NativeSave(value Value) {
	if !thread.isController() {
		return
	}
	if thread.World.storageID == "" {
		thread.nativeResult("disabled", "")
		return
	}
	if err := writeSave(thread.World.storageID, value.String()); err != nil {
		thread.nativeResult("error", "")
		return
	}
	thread.nativeResult("ok", "")
}

func (thread *Thread) NativeLoad() {
	if !thread.isController() {
		return
	}
	if thread.World.storageID == "" {
		thread.nativeResult("disabled", "")
		return
	}
	text, err := readSave(thread.World.storageID)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		thread.nativeResult("missing", "")
	case err != nil:
		thread.nativeResult("error", "")
	default:
		thread.nativeResult("ok", text)
	}
}
