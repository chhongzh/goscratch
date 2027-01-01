package runtime

import (
	"math"
	"math/rand/v2"
	"strings"
)

func (target *Target) CostumeName() string {
	if target.Costume < 0 || target.Costume >= len(target.Costumes) {
		return ""
	}
	return target.Costumes[target.Costume].Name
}

func (target *Target) selectCostume(value Value) bool {
	count := len(target.Costumes)
	if count == 0 {
		return false
	}
	if value.kind == stringKind {
		for index, costume := range target.Costumes {
			if value.text == costume.Name {
				target.Costume = index
				return true
			}
		}
		switch value.text {
		case "next costume", "next backdrop":
			target.stepCostume(1)
			return true
		case "previous costume", "previous backdrop":
			target.stepCostume(-1)
			return true
		case "random backdrop":
			if count > 1 {
				target.stepCostume(rand.IntN(count-1) + 1)
			}
			return true
		}
	}
	number := value.numeric()
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return false
	}
	target.Costume = int(Mod(Round(number)-1, float64(count)))
	return true
}

func (target *Target) stepCostume(delta int) bool {
	count := len(target.Costumes)
	if count == 0 {
		return false
	}
	target.Costume = ((target.Costume%count+delta)%count + count) % count
	return true
}

func (thread *Thread) SwitchCostume(value Value) {
	if thread.Self.IsStage {
		thread.Backdrop(value, false)
		return
	}
	thread.Self.selectCostume(value)
}

func (thread *Thread) NextCostume() {
	if thread.Self.IsStage {
		thread.NextBackdrop()
		return
	}
	thread.Self.stepCostume(1)
}

func (thread *Thread) Backdrop(value Value, wait bool) {
	if thread.World.Stage.selectCostume(value) {
		thread.triggerBackdrop(wait)
	}
}

func (thread *Thread) NextBackdrop() {
	if thread.World.Stage.stepCostume(1) {
		thread.triggerBackdrop(false)
	}
}

func (thread *Thread) triggerBackdrop(wait bool) {
	world := thread.World
	listeners := world.dispatch("backdrop", world.Stage.CostumeName(), nil, true, wait)
	if thread.cancelled {
		thread.finish()
	}
	thread.waitFor(listeners)
}

func (thread *Thread) SetSize(size float64) {
	if thread.Self.IsStage {
		return
	}
	thread.Self.Size = clamp(size, 0, math.MaxFloat64)
}

func (thread *Thread) Effect(name string, value float64, relative bool) {
	name = strings.ToLower(name)
	target := thread.Self
	switch name {
	case "ghost":
		if relative {
			value += target.Ghost
		}
		target.Ghost = clamp(value, 0, 100)
	case "brightness":
		if relative {
			value += target.Brightness
		}
		target.Brightness = clamp(value, -100, 100)
	case "color", "fisheye", "whirl", "pixelate", "mosaic":
		if target.Effects == nil {
			target.Effects = make(map[string]float64)
		}
		if relative {
			value += target.Effects[name]
		}
		target.Effects[name] = value
	}
}

func (thread *Thread) ClearEffects() { thread.Self.clearEffects() }

func (target *Target) clearEffects() {
	target.Ghost, target.Brightness = 0, 0
	clear(target.Effects)
}
