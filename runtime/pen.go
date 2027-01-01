package runtime

import (
	"image/color"
	"strconv"
	"strings"
)

type PenState struct {
	Down                              bool
	Size, Hue, Saturation, Brightness float64
	Color                             color.NRGBA
}

func (value Value) Color() color.NRGBA {
	var packed uint32
	if hex, found := strings.CutPrefix(value.String(), "#"); found {
		if len(hex) == 3 {
			hex = strings.Repeat(hex[:1], 2) + strings.Repeat(hex[1:2], 2) + strings.Repeat(hex[2:], 2)
		}
		if len(hex) == 6 {
			parsed, _ := strconv.ParseUint(hex, 16, 24)
			packed = uint32(parsed)
		}
	} else {
		packed = uint32(int64(value.Number()))
	}
	alpha := uint8(packed >> 24)
	if alpha == 0 {
		alpha = 255
	}
	return color.NRGBA{R: uint8(packed >> 16), G: uint8(packed >> 8), B: uint8(packed), A: alpha}
}

func (thread *Thread) SetXY(posX, posY float64) {
	self := thread.Self
	fromX, fromY := self.X, self.Y
	self.X, self.Y = posX, posY
	if self.Pen.Down && thread.World.OnPen != nil && (fromX != posX || fromY != posY) {
		thread.World.OnPen(fromX, fromY, posX, posY, self.Pen)
	}
}
