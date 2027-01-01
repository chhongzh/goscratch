package runtime

import (
	"math"
	"math/rand/v2"
)

func (thread *Thread) Move(steps float64) {
	angle := (90 - thread.Self.Direction) * (math.Pi / 180)
	sine, cosine := math.Sincos(angle)
	thread.SetXY(thread.Self.X+steps*cosine, thread.Self.Y+steps*sine)
}

func (thread *Thread) Turn(degrees float64) { thread.Point(thread.Self.Direction + degrees) }

func (thread *Thread) Point(direction float64) {
	if !thread.Self.IsStage && !math.IsNaN(direction) && !math.IsInf(direction, 0) {
		thread.Self.Direction = 180 - Mod(180-direction, 360)
	}
}

func (thread *Thread) PointTowards(name string) {
	if name == "_random_" {
		thread.Point(float64(rand.IntN(360) - 179))
		return
	}
	if posX, posY, found := thread.position(name); found {
		thread.Point(90 - math.Atan2(posY-thread.Self.Y, posX-thread.Self.X)*(180/math.Pi))
	}
}

func (thread *Thread) GoTo(name string) {
	if posX, posY, found := thread.position(name); found {
		thread.SetXY(posX, posY)
	}
}

func (thread *Thread) position(name string) (float64, float64, bool) {
	switch name {
	case "_mouse_":
		return thread.World.MouseX, thread.World.MouseY, true
	case "_random_":
		return float64(rand.IntN(StageWidth+1) - StageWidth/2), float64(rand.IntN(StageHeight+1) - StageHeight/2), true
	default:
		if target := thread.World.targetNamed(name); target != nil {
			return target.X, target.Y, true
		}
		return 0, 0, false
	}
}

func (thread *Thread) Glide(seconds, posX, posY float64) {
	if thread.Self.IsStage {
		return
	}
	if !(seconds > 0) {
		thread.SetXY(posX, posY)
		return
	}
	startFrame := thread.frame()
	startX, startY := thread.Self.X, thread.Self.Y
	for {
		thread.Yield()
		elapsed := float64(thread.frame()-startFrame) / float64(thread.World.TickRate)
		if elapsed >= seconds {
			break
		}
		fraction := elapsed / seconds
		thread.SetXY(startX+(posX-startX)*fraction, startY+(posY-startY)*fraction)
	}
	thread.SetXY(posX, posY)
}

func (thread *Thread) GlideTo(seconds float64, name string) {
	if posX, posY, found := thread.position(name); found {
		thread.Glide(seconds, posX, posY)
	}
}

func (world *World) bounds(target *Target) (left, bottom, right, top float64) {
	if world.CostumeBounds != nil {
		return world.CostumeBounds(target)
	}
	if target.IsStage {
		return -StageWidth / 2, -StageHeight / 2, StageWidth / 2, StageHeight / 2
	}
	return target.X, target.Y, target.X, target.Y
}

func (thread *Thread) Bounce() {
	if thread.Self.IsStage {
		return
	}
	left, bottom, right, top := thread.World.bounds(thread.Self)
	distances := [...]float64{max(0, left+StageWidth/2), max(0, StageHeight/2-top), max(0, StageWidth/2-right), max(0, bottom+StageHeight/2)}
	nearest := 0
	for edge, distance := range distances {
		if distance < distances[nearest] {
			nearest = edge
		}
	}
	if distances[nearest] > 0 {
		return
	}
	direction := thread.Self.Direction * (math.Pi / 180)
	deltaX, deltaY := math.Sincos(direction)
	moveX, moveY := 0.0, 0.0
	switch nearest {
	case 0:
		deltaX = max(0.2, math.Abs(deltaX))
		moveX = -StageWidth/2 - left
	case 1:
		deltaY = -max(0.2, math.Abs(deltaY))
		moveY = StageHeight/2 - top
	case 2:
		deltaX = -max(0.2, math.Abs(deltaX))
		moveX = StageWidth/2 - right
	case 3:
		deltaY = max(0.2, math.Abs(deltaY))
		moveY = -StageHeight/2 - bottom
	}
	thread.Point(math.Atan2(deltaX, deltaY) * (180 / math.Pi))
	thread.SetXY(thread.Self.X+moveX, thread.Self.Y+moveY)
}

func (thread *Thread) Touching(name string) bool {
	world, target := thread.World, thread.Self
	left, bottom, right, top := world.bounds(target)
	switch name {
	case "_mouse_":
		if world.HitTest != nil {
			return world.HitTest(target, world.MouseX, world.MouseY)
		}
		return world.MouseX >= left && world.MouseX <= right && world.MouseY >= bottom && world.MouseY <= top
	case "_edge_":
		return !target.IsStage && (left <= -StageWidth/2 || right >= StageWidth/2 || bottom <= -StageHeight/2 || top >= StageHeight/2)
	}
	other := world.targetNamed(name)
	if other == nil || other.IsStage || !target.Visible {
		return false
	}
	for _, candidate := range world.Targets {
		if candidate == target || !candidate.Visible || (candidate != other && candidate.original != other) {
			continue
		}
		if world.TouchingTarget != nil {
			if world.TouchingTarget(target, candidate) {
				return true
			}
			continue
		}
		otherLeft, otherBottom, otherRight, otherTop := world.bounds(candidate)
		if left <= otherRight && right >= otherLeft && bottom <= otherTop && top >= otherBottom {
			return true
		}
	}
	return false
}

func (thread *Thread) Distance(name string) float64 {
	if thread.Self.IsStage || name == "_random_" {
		return 10000
	}
	if name != "_mouse_" {
		if target := thread.World.targetNamed(name); target == nil || target.IsStage {
			return 10000
		}
	}
	posX, posY, _ := thread.position(name)
	return math.Hypot(posX-thread.Self.X, posY-thread.Self.Y)
}
