package runtime

type WorldStats struct {
	Frame           int64
	Clones, Threads int
}

func (world *World) Stats() WorldStats {
	return WorldStats{Frame: world.gameFrame, Clones: world.cloneCount, Threads: len(world.threads)}
}

func (target *Target) IsClone() bool { return target.original != nil }

func (world *World) ScriptState(target *Target, index int) string {
	thread := world.byScript[scriptKey{target, index}]
	switch {
	case thread == nil || thread.done || thread.cancelled:
		return "Idle"
	case thread.question != nil:
		return "Waiting for answer"
	case thread.playing != nil:
		return "Waiting for sound"
	case len(thread.listeners) != 0:
		return "Waiting for scripts"
	case thread.wake > thread.frame()+1:
		return "Sleeping"
	case thread.warpDepth > 0:
		return "Warp"
	default:
		return "Runnable"
	}
}
