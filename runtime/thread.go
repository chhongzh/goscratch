package runtime

import (
	"context"
	"iter"
	"math"
	"strings"
	"time"
)

const (
	maxProcedureDepth = 4096
	warpCheckInterval = 256
	warpTimeSlice     = 4 * time.Millisecond
)

type Thread struct {
	ctx      context.Context
	cancel   context.CancelFunc
	frames   []Frame
	location Frame
	World    *World
	Self     *Target

	script                scriptKey
	next                  func() (struct{}, bool)
	stop                  func()
	yield                 func(struct{}) bool
	done, cancelled       bool
	wake                  int64
	warpDepth, warpChecks int
	warpDeadline          time.Time
	procedureDepth        int
	question              *question
	listeners             []*Thread
	playing               func() bool
	soundGeneration       uint64
}

type scriptStopped struct{}

func (thread *Thread) resume() bool {
	if thread.next == nil {
		thread.next, thread.stop = iter.Pull(func(yield func(struct{}) bool) {
			defer func() {
				thread.yield = nil
				if failure := recover(); failure != nil {
					if _, stopped := failure.(scriptStopped); !stopped {
						thread.World.fail(thread, failure)
					}
				}
			}()
			thread.yield = yield
			thread.Self.Scripts[thread.script.index].Run(thread)
		})
	}
	_, running := thread.next()
	return running
}

func (thread *Thread) finish() {
	thread.cancelled = true
	if thread.World.current == thread && thread.yield != nil {
		panic(scriptStopped{})
	}
}

func (thread *Thread) frame() int64 {
	if thread.script.control() {
		return thread.World.controlFrame
	}
	return thread.World.gameFrame
}

func (thread *Thread) suspend() {
	if thread.yield == nil || thread.World.current != thread {
		return
	}
	if thread.cancelled || thread.Context().Err() != nil || !thread.yield(struct{}{}) || thread.Context().Err() != nil {
		panic(scriptStopped{})
	}
}

func (thread *Thread) Yield() {
	thread.wake = thread.frame() + 1
	thread.suspend()
}

func (thread *Thread) Loop() {
	if thread.cancelled {
		thread.finish()
		return
	}
	if thread.warpDepth == 0 {
		thread.Yield()
		return
	}
	thread.warpChecks++
	if thread.warpChecks%warpCheckInterval == 0 && time.Now().After(thread.warpDeadline) {
		thread.Yield()
	}
}

func (thread *Thread) EnterWarp() {
	if thread.warpDepth == 0 {
		thread.startWarpSlice()
	}
	thread.warpDepth++
}

func (thread *Thread) LeaveWarp() {
	if thread.warpDepth > 0 {
		thread.warpDepth--
	}
}

func (thread *Thread) startWarpSlice() {
	thread.warpDeadline = time.Now().Add(warpTimeSlice)
}

func (thread *Thread) EnterProcedure() {
	if thread.procedureDepth >= maxProcedureDepth {
		panic("custom block recursion limit exceeded")
	}
	thread.procedureDepth++
}

func (thread *Thread) LeaveProcedure() {
	if thread.procedureDepth > 0 {
		thread.procedureDepth--
	}
}

func (thread *Thread) Wait(seconds float64) {
	thread.wake = thread.frame() + thread.framesFor(seconds)
	thread.suspend()
}

func (thread *Thread) framesFor(seconds float64) int64 {
	frames := math.Ceil(seconds * float64(thread.World.TickRate))
	if !(frames >= 1) {
		return 1
	}
	return int64(min(frames, float64(uint64(1)<<52)))
}

func (thread *Thread) Broadcast(name string, wait bool) {
	listeners := thread.World.dispatch("broadcast", name, nil, true, wait)
	if thread.cancelled {
		thread.finish()
	}
	thread.waitFor(listeners)
}

func (thread *Thread) waitFor(listeners []*Thread) {
	if len(listeners) != 0 {
		thread.listeners = listeners
		thread.suspend()
	}
}

func (thread *Thread) waiting() bool {
	for _, listener := range thread.listeners {
		if listener != thread && !listener.done && !listener.cancelled {
			return true
		}
	}
	thread.listeners = nil
	return false
}

func (thread *Thread) Stop(mode string) {
	switch mode {
	case "all":
		thread.World.StopAll()
		thread.finish()
	case "this script":
		thread.finish()
	case "other scripts in sprite", "other scripts in stage":
		for _, other := range thread.World.threads {
			if other != thread && other.Self == thread.Self {
				other.cancelled = true
			}
		}
		thread.World.updateQuestion()
	}
}

func (thread *Thread) canCallNative() bool {
	return thread.World.current == thread && thread.Self == thread.script.target && !thread.Self.IsClone() && !thread.cancelled
}

func (thread *Thread) NativeStart() {
	if thread.canCallNative() {
		thread.World.GreenFlag()
		thread.finish()
	}
}

func (thread *Thread) NativePause() {
	if thread.canCallNative() {
		thread.World.Pause()
	}
}

func (thread *Thread) NativeResume() {
	if thread.canCallNative() {
		thread.World.Resume()
	}
}

func (thread *Thread) NativeStop() {
	if thread.canCallNative() {
		thread.World.StopAll()
		thread.finish()
	}
}

func (thread *Thread) NativeExit() {
	if thread.canCallNative() {
		thread.World.Close()
		thread.finish()
	}
}

func (thread *Thread) Timer() float64 {
	start := thread.World.timerStart
	if thread.script.control() {
		start = thread.World.controlStart
	}
	return float64(thread.frame()-start) / float64(thread.World.TickRate)
}

func (thread *Thread) ResetTimer() { thread.World.resetTimer() }

func (thread *Thread) Key(key string) bool {
	key = normalizeKey(key)
	if key != "any" {
		return thread.World.Keys[key]
	}
	for _, pressed := range thread.World.Keys {
		if pressed {
			return true
		}
	}
	return false
}

func normalizeKey(key string) string {
	key = strings.ToLower(key)
	switch key {
	case " ", "spacebar", "32":
		return "space"
	case "arrowleft", "37":
		return "left arrow"
	case "arrowup", "38":
		return "up arrow"
	case "arrowright", "39":
		return "right arrow"
	case "arrowdown", "40":
		return "down arrow"
	case "13":
		return "enter"
	default:
		return key
	}
}

func matchEvent(event, argument, expected string) bool {
	switch event {
	case "key":
		argument = normalizeKey(argument)
		return argument == "any" || argument == expected
	case "broadcast":
		return strings.EqualFold(argument, expected)
	default:
		return argument == expected
	}
}
