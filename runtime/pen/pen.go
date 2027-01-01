package pen

import (
	"context"
	"image/color"
	"math"

	rt "github.com/chhongzh/goscratch/runtime"
)

func state(thread *rt.Thread) *rt.PenState {
	pen := &thread.Self.Pen
	if pen.Size == 0 {
		*pen = rt.PenState{Size: 1, Hue: 200.0 / 3, Saturation: 100, Brightness: 100, Color: color.NRGBA{B: 255, A: 255}}
	}
	return pen
}

func Clear(_ context.Context, thread *rt.Thread) error {
	if clearPen := thread.World.OnClearPen; clearPen != nil {
		clearPen()
	}
	return nil
}

func Stamp(_ context.Context, thread *rt.Thread) error {
	if stamp := thread.World.OnStamp; stamp != nil {
		stamp(thread.Self)
	}
	return nil
}

func Down(_ context.Context, thread *rt.Thread) error {
	pen := state(thread)
	if !pen.Down && thread.World.OnPen != nil {
		self := thread.Self
		thread.World.OnPen(self.X, self.Y, self.X, self.Y, *pen)
	}
	pen.Down = true
	return nil
}

func Up(_ context.Context, thread *rt.Thread) error {
	thread.Self.Pen.Down = false
	return nil
}

func SetSize(_ context.Context, thread *rt.Thread, size rt.Value) error {
	state(thread).Size = min(1200, max(1, size.Number()))
	return nil
}

func ChangeSize(ctx context.Context, thread *rt.Thread, delta rt.Value) error {
	return SetSize(ctx, thread, rt.Num(state(thread).Size+delta.Number()))
}

func SetColor(_ context.Context, thread *rt.Thread, value rt.Value) error {
	pen := state(thread)
	pen.Color = value.Color()
	red, green, blue := float64(pen.Color.R), float64(pen.Color.G), float64(pen.Color.B)
	peak := max(red, green, blue)
	delta := peak - min(red, green, blue)
	pen.Brightness, pen.Saturation, pen.Hue = peak*100/255, 0, 0
	if delta > 0 {
		pen.Saturation = delta * 100 / peak
		switch peak {
		case red:
			pen.Hue = (green - blue) / delta
		case green:
			pen.Hue = 2 + (blue-red)/delta
		case blue:
			pen.Hue = 4 + (red-green)/delta
		}
		pen.Hue = rt.Mod(pen.Hue, 6) * 100 / 6
	}
	return nil
}

func SetParam(_ context.Context, thread *rt.Thread, param, value rt.Value) error {
	return setParam(state(thread), param.String(), value.Number(), false)
}

func ChangeParam(_ context.Context, thread *rt.Thread, param, value rt.Value) error {
	return setParam(state(thread), param.String(), value.Number(), true)
}

func setParam(pen *rt.PenState, param string, value float64, relative bool) error {
	adjust := func(current float64) float64 {
		if relative {
			return value + current
		}
		return value
	}
	switch param {
	case "color":
		pen.Hue = rt.Mod(adjust(pen.Hue), 100)
	case "brightness":
		pen.Brightness = min(100, max(0, adjust(pen.Brightness)))
	case "saturation":
		pen.Saturation = min(100, max(0, adjust(pen.Saturation)))
	case "transparency":
		transparency := min(100, max(0, adjust(100-float64(pen.Color.A)*100/255)))
		pen.Color.A = uint8(math.Round((100 - transparency) * 255 / 100))
		return nil
	default:
		return nil
	}
	channel := func(offset float64) uint8 {
		sector := math.Mod(offset+pen.Hue*6/100, 6)
		fraction := max(0, min(sector, 4-sector, 1))
		return uint8(math.Round(255 * pen.Brightness / 100 * (1 - fraction*pen.Saturation/100)))
	}
	pen.Color.R, pen.Color.G, pen.Color.B = channel(5), channel(3), channel(1)
	return nil
}
