package runtime

import (
	"cmp"
	"maps"
	"math"
	"slices"
)

const maxClones = 300

func (target *Target) copy() *Target {
	clone := *target
	clone.Vars = slices.Clone(target.Vars)
	clone.Lists = slices.Clone(target.Lists)
	for index, list := range clone.Lists {
		clone.Lists[index] = slices.Clone(list)
	}
	clone.Effects = maps.Clone(target.Effects)
	return &clone
}

func (target *Target) isController() bool {
	return target != nil && target.Controller && target.original == nil
}

func (world *World) targetNamed(name string) *Target {
	for _, target := range world.Targets {
		if target.original == nil && target.Name == name {
			return target
		}
	}
	return nil
}

func (thread *Thread) Clone(name string) {
	world := thread.World
	if world.cloneCount >= maxClones || world.Exited || world.Stopped {
		return
	}
	source := thread.Self
	if name != "_myself_" {
		source = world.targetNamed(name)
	}
	if source == nil || source.IsStage {
		return
	}
	clone := source.copy()
	clone.original = source.original
	if clone.original == nil {
		clone.original = source
	}
	clone.Controller, clone.Speech, clone.Thinking = false, "", false
	ordered := world.spritesByLayer()
	index := slices.Index(ordered, source)
	if index < 0 {
		return
	}
	world.Targets = append(world.Targets, clone)
	world.cloneCount++
	world.registerTimerHats(clone)
	assignLayers(slices.Insert(ordered, index, clone))
	world.dispatch("clone", "", clone, false, false)
}

func (thread *Thread) DeleteClone() {
	world, target := thread.World, thread.Self
	if target.original == nil {
		return
	}
	if index := slices.Index(world.Targets, target); index >= 0 {
		world.Targets = slices.Delete(world.Targets, index, index+1)
		world.cloneCount--
		world.timerScripts = slices.DeleteFunc(world.timerScripts, func(key scriptKey) bool {
			if key.target == target {
				delete(world.timerHats, key)
				return true
			}
			return false
		})
		for _, other := range world.threads {
			if other.Self == target {
				other.cancelled = true
			}
		}
		world.updateQuestion()
	}
	thread.finish()
}

func (world *World) spritesByLayer() []*Target {
	ordered := make([]*Target, 0, len(world.Targets))
	for _, target := range world.Targets {
		if !target.IsStage {
			ordered = append(ordered, target)
		}
	}
	slices.SortStableFunc(ordered, func(left, right *Target) int { return cmp.Compare(left.Layer, right.Layer) })
	return ordered
}

func assignLayers(ordered []*Target) {
	for index, target := range ordered {
		target.Layer = index + 1
	}
}

func (thread *Thread) Layer(front bool) {
	if front {
		thread.ShiftLayer(len(thread.World.Targets))
	} else {
		thread.ShiftLayer(-len(thread.World.Targets))
	}
}

func (thread *Thread) ShiftLayer(delta int) {
	if thread.Self.IsStage || delta == 0 {
		return
	}
	ordered := thread.World.spritesByLayer()
	index := slices.Index(ordered, thread.Self)
	if index < 0 {
		return
	}
	next := index + min(max(delta, -index), len(ordered)-1-index)
	ordered = slices.Delete(ordered, index, index+1)
	assignLayers(slices.Insert(ordered, next, thread.Self))
}

func (thread *Thread) Property(property, object string) Value {
	target := thread.World.targetNamed(object)
	if object == "_stage_" {
		target = thread.World.Stage
	}
	if target == nil {
		return Num(0)
	}
	if target.IsStage {
		switch property {
		case "backdrop #", "background #":
			return Num(float64(target.Costume + 1))
		case "backdrop name", "background name":
			return Str(target.CostumeName())
		}
	} else {
		switch property {
		case "x position":
			return Num(target.X)
		case "y position":
			return Num(target.Y)
		case "direction":
			return Num(target.Direction)
		case "costume #":
			return Num(float64(target.Costume + 1))
		case "costume name":
			return Str(target.CostumeName())
		case "size":
			return Num(target.Size)
		}
	}
	if property == "volume" {
		return Num(target.Volume)
	}
	if index := slices.Index(target.VarNames, property); index >= 0 && index < len(target.Vars) {
		return target.Vars[index]
	}
	return Num(0)
}

func clamp(number, lower, upper float64) float64 {
	if math.IsNaN(number) {
		number = 0
	}
	return min(max(number, lower), upper)
}
