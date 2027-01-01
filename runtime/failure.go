package runtime

import (
	"context"
	"fmt"
	"runtime/debug"
	"slices"
)

type Frame struct {
	Procedure string `json:"procedure,omitempty"`
	Block     string `json:"block"`
	Operation string `json:"operation"`
}

type Failure struct {
	Kind    string  `json:"kind"`
	Message string  `json:"message"`
	Target  string  `json:"target"`
	Event   string  `json:"event"`
	Frames  []Frame `json:"frames"`
	Stack   string  `json:"stack"`
}

type nativeFailure struct{ err error }

func (world *World) Context() context.Context { return world.ctx }

func (thread *Thread) Context() context.Context {
	if thread.ctx == nil {
		return thread.World.Context()
	}
	return thread.ctx
}

func (thread *Thread) At(block, operation string) {
	thread.location.Block, thread.location.Operation = block, operation
}

func (thread *Thread) EnterFrame(name string) {
	thread.frames = append(thread.frames, thread.location)
	thread.location.Procedure = name
	thread.At("", name)
}

func (thread *Thread) LeaveFrame() {
	if failure := recover(); failure != nil {
		panic(failure)
	}
	last := len(thread.frames) - 1
	thread.location = thread.frames[last]
	thread.frames = thread.frames[:last]
}

type NativeCall struct {
	thread   *Thread
	previous Frame
}

func (thread *Thread) NativeAt(block, opcode string) NativeCall {
	if thread.Context().Err() != nil {
		thread.finish()
	}
	call := NativeCall{thread, thread.location}
	thread.At(block, opcode)
	return call
}

func (call NativeCall) Check(err error) {
	if call.thread.Context().Err() != nil {
		call.thread.finish()
		return
	}
	if err != nil {
		panic(nativeFailure{err})
	}
	call.thread.location = call.previous
}

func (call NativeCall) Value(value Value, err error) Value {
	call.Check(err)
	return value
}

func (call NativeCall) Boolean(value bool, err error) bool {
	call.Check(err)
	return value
}

func (thread *Thread) Await(work func(context.Context) error) error {
	ctx := thread.Context()
	if err := ctx.Err(); err != nil {
		return err
	}
	result := make(chan error, 1)
	go func() {
		defer func() {
			if failure := recover(); failure != nil {
				result <- fmt.Errorf("native worker panic: %v\n%s", failure, debug.Stack())
			}
		}()
		result <- work(ctx)
	}()
	for {
		select {
		case err := <-result:
			return err
		case <-ctx.Done():
			return ctx.Err()
		default:
			thread.Yield()
		}
	}
}

func (world *World) fail(thread *Thread, cause any) {
	if world.Failure != nil || world.Exited {
		return
	}
	failure := &Failure{Kind: "Runtime panic", Target: "Runtime", Message: fmt.Sprint(cause), Stack: string(debug.Stack())}
	if native, ok := cause.(nativeFailure); ok {
		failure.Kind, failure.Message = "Native error", native.err.Error()
	}
	if thread != nil {
		failure.Target = thread.Self.Name
		if thread.Self.IsClone() {
			failure.Target += " (clone)"
		}
		if thread.script.index < len(thread.Self.Scripts) {
			failure.Event = thread.Self.Scripts[thread.script.index].Event
		}
		failure.Frames = append(slices.Clone(thread.frames), thread.location)
	}
	world.Failure = failure
	world.cancel()
	world.commands = []worldCommand{stopWorld}
	world.Stopped = true
	for _, active := range world.threads {
		active.cancelled = true
	}
}

func (world *World) Recover() {
	if cause := recover(); cause != nil {
		world.fail(world.current, cause)
		world.settle()
	}
}
