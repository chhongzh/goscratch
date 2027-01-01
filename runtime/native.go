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
	if thread.World.controller != nil {
		self = thread.World.controller
	}
	if slot := self.StatusSlot - 1; slot >= 0 && slot < len(self.Vars) {
		self.Vars[slot] = Str(status)
	}
	if slot := self.ResultSlot - 1; slot >= 0 && slot < len(self.Vars) {
		self.Vars[slot] = Str(result)
	}
}

func (thread *Thread) GetIsCompiled() bool { return true }

func (thread *Thread) NativePlatform() Value {
	if !thread.canCallNative() {
		return Str("")
	}
	platform := runtime.GOOS + "/" + runtime.GOARCH
	thread.nativeResult("ok", platform)
	return Str(platform)
}

func (thread *Thread) NativeTitle(value Value) {
	if !thread.canCallNative() {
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
	if !thread.canCallNative() {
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
	if !thread.canCallNative() {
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
	if !thread.canCallNative() {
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

func (thread *Thread) NativeLoad() Value {
	if !thread.canCallNative() {
		return Str("")
	}
	if thread.World.storageID == "" {
		thread.nativeResult("disabled", "")
		return Str("")
	}
	text, err := readSave(thread.World.storageID)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		thread.nativeResult("missing", "")
	case err != nil:
		thread.nativeResult("error", "")
	default:
		thread.nativeResult("ok", text)
		return Str(text)
	}
	return Str("")
}
