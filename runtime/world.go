package runtime

import (
	"context"
	"slices"
)

const (
	TicksPerSecond = 30
	StageWidth     = 480
	StageHeight    = 360
)

type Project struct {
	Cloud     CloudConfig
	Targets   []*Target
	TickRate  int
	MaxFPS    int
	Controls  bool
	Debug     bool
	Title     string
	StorageID string
}

type Target struct {
	Name                          string
	IsStage, Visible, Draggable   bool
	Controller                    bool
	ResultSlot, StatusSlot        int
	X, Y, Direction, Size, Volume float64
	Ghost, Brightness, Pitch, Pan float64
	Effects                       map[string]float64
	Pen                           PenState
	RotationStyle                 string
	Costume, Layer                int
	Costumes                      []Costume
	Sounds                        []Sound
	Vars                          []Value
	VarNames                      []string
	VarMonitors                   []VariableMonitor
	Lists                         []List
	ListMonitors                  []ListMonitor
	Scripts                       []Script
	Speech                        string
	Thinking                      bool
	original                      *Target
	speechVersion                 uint64
}

type VariableMonitor struct {
	Mode              string
	Visible, Discrete bool
	X, Y, Min, Max    float64
}

type Costume struct {
	Name, File                   string
	CenterX, CenterY, Resolution float64
}

type Sound struct {
	Name, File        string
	Rate, SampleCount int
}

type Script struct {
	Event, Arg string
	Control    bool
	Run        func(*Thread)
	Threshold  func(*Thread) float64
}

type World struct {
	cloudConfig              CloudConfig
	cloud                    *cloudSession
	OnCloudError             func(error)
	ctx                      context.Context
	cancel                   context.CancelFunc
	Failure                  *Failure
	TickRate                 int
	Stage                    *Target
	controller               *Target
	Targets                  []*Target
	Answer                   string
	Username                 string
	MouseX, MouseY           float64
	MouseDown                bool
	Keys                     map[string]bool
	Question                 string
	Asking                   bool
	QuestionTarget           *Target
	QuestionID               uint64
	Paused, Stopped, Exited  bool
	OnSay                    func(*Target, string, bool)
	OnSound                  func(*Target, Sound) func() bool
	OnStopSounds             func()
	OnPause                  func(bool)
	OnTitle                  func(string)
	OnWindow                 func(width, height int)
	OnFullscreen             func(bool)
	storageID                string
	OnAsk                    func(*Target, string)
	OnPen                    func(fromX, fromY, toX, toY float64, pen PenState)
	OnClearPen               func()
	OnStamp                  func(*Target)
	HitTest                  func(*Target, float64, float64) bool
	CostumeBounds            func(*Target) (left, bottom, right, top float64)
	TouchingTarget           func(*Target, *Target) bool
	TouchingColor            func(*Target, Value, Value, bool) bool
	Loudness                 func() float64
	threads                  []*Thread
	byScript                 map[scriptKey]*Thread
	timerHats                map[scriptKey]bool
	timerScripts             []scriptKey
	questions                []*question
	activeQuestion           *question
	current                  *Thread
	commands                 []worldCommand
	ticking, settling        bool
	gameFrame, controlFrame  int64
	timerStart, controlStart int64
	soundGeneration          uint64
	cloneCount               int
}

type scriptKey struct {
	target *Target
	index  int
}

type worldCommand uint8

const (
	startWorld worldCommand = iota
	stopWorld
	exitWorld
)

func New(project *Project) *World {
	return NewContext(context.Background(), project)
}

func NewContext(ctx context.Context, project *Project) *World {
	ctx, cancel := context.WithCancel(ctx)
	world := &World{
		ctx: ctx, cancel: cancel,
		TickRate:  TicksPerSecond,
		Keys:      make(map[string]bool),
		byScript:  make(map[scriptKey]*Thread),
		timerHats: make(map[scriptKey]bool),
	}
	if project != nil {
		if project.TickRate > 0 {
			world.TickRate = project.TickRate
		}
		world.storageID = project.StorageID
		world.cloudConfig = project.Cloud
		world.Targets = make([]*Target, 0, len(project.Targets))
		for _, initial := range project.Targets {
			if initial == nil {
				continue
			}
			target := initial.copy()
			target.VarMonitors = slices.Clone(initial.VarMonitors)
			target.ListMonitors = slices.Clone(initial.ListMonitors)
			target.original = nil
			if target.Controller {
				world.controller = target
			}
			if len(world.Targets) == 0 {
				world.Stage = target
				target.IsStage = true
			}
			world.Targets = append(world.Targets, target)
			world.registerTimerHats(target)
		}
	}
	if world.Stage == nil {
		world.Stage = &Target{Name: "Stage", IsStage: true, Visible: true, Size: 100, Volume: 100}
		world.Targets = append(world.Targets, world.Stage)
	}
	return world
}

func (world *World) GreenFlag() { world.command(startWorld) }

func (world *World) StopAll() { world.command(stopWorld) }

func (world *World) Close() { world.cancel(); world.command(exitWorld) }

func (world *World) Pause() {
	if !world.Stopped && !world.Exited {
		world.setPaused(true)
	}
}

func (world *World) Resume() { world.setPaused(false) }

func (world *World) setPaused(paused bool) {
	if world.Paused == paused {
		return
	}
	world.Paused = paused
	if world.OnPause != nil {
		world.OnPause(paused)
	}
	world.updateQuestion()
}

func (world *World) command(command worldCommand) {
	if world.Exited || (world.Failure != nil && command != exitWorld) {
		return
	}
	for _, thread := range world.threads {
		thread.cancel()
	}
	world.commands = append(world.commands, command)
	if !world.ticking {
		world.settle()
	}
}

func (world *World) settle() {
	if world.current != nil || world.settling {
		return
	}
	world.settling = true
	defer func() { world.settling = false }()
	for {
		world.prune()
		if len(world.commands) == 0 {
			return
		}
		command := world.commands[0]
		world.commands = world.commands[1:]
		if world.Exited {
			continue
		}
		world.Stopped = command != startWorld
		if world.cloud != nil {
			world.cloud.cancel()
			world.cloud = nil
		}
		world.Exited = command == exitWorld
		for _, thread := range world.threads {
			thread.cancelled = true
		}
		clear(world.questions)
		world.questions = world.questions[:0]
		world.updateQuestion()
		world.stopSounds()
		world.setPaused(false)
		world.prune()
		for _, target := range world.Targets {
			if target.Speech != "" || target.Thinking {
				world.say(target, "", false)
			}
		}
		world.Targets = slices.DeleteFunc(world.Targets, func(target *Target) bool { return target.original != nil })
		world.timerScripts = slices.DeleteFunc(world.timerScripts, func(key scriptKey) bool { return key.target.original != nil })
		world.cloneCount = 0
		clear(world.timerHats)
		if command == startWorld {
			world.startCloud()
			world.resetTimer()
			for _, target := range world.Targets {
				target.clearEffects()
				target.Pitch, target.Pan = 0, 0
			}
			world.dispatch("flag", "", nil, false, false)
		}
	}
}

func (world *World) Tick() bool {
	defer world.Recover()
	if world.Failure != nil {
		return false
	}
	if world.ctx.Err() != nil {
		world.Close()
		return false
	}
	if world.Exited || world.ticking || world.current != nil || world.settling {
		return len(world.threads) != 0
	}
	world.ticking = true
	defer func() { world.ticking = false }()
	world.controlFrame++
	if !world.Paused && !world.Stopped {
		world.gameFrame++
	}
	if world.cloud != nil {
		world.cloud.receive(world)
	}
	world.checkTimerHats()
	world.runReady()
	world.settle()
	if world.cloud != nil {
		world.cloud.publish(world.Stage)
	}
	return len(world.threads) != 0
}

func (world *World) runReady() {
	const maxDispatchRounds = 64
	previous := 0
	for range maxDispatchRounds {
		count := len(world.threads)
		waiting, finished := false, false
		for index, thread := range world.threads {
			if len(world.commands) > 0 {
				return
			}
			if index < previous && len(thread.listeners) == 0 {
				continue
			}
			if thread.done || thread.cancelled || !world.canRun(thread.script) || thread.wake > thread.frame() || thread.question != nil {
				continue
			}
			if thread.waiting() {
				waiting = true
				continue
			}
			if thread.playing != nil {
				if thread.soundGeneration == world.soundGeneration && thread.playing() {
					continue
				}
				thread.playing = nil
			}
			world.resume(thread)
			finished = finished || thread.done
		}
		if len(world.threads) == count && !(waiting && finished) {
			return
		}
		previous = count
	}
}

func (world *World) resume(thread *Thread) {
	world.current = thread
	defer func() { world.current = nil }()
	thread.warpChecks = 0
	if thread.warpDepth > 0 {
		thread.startWarpSlice()
	}
	thread.done = !thread.resume()
}

func (world *World) prune() {
	kept := world.threads[:0]
	var suspended []*Thread
	for _, thread := range world.threads {
		if !thread.done && !thread.cancelled {
			kept = append(kept, thread)
			continue
		}
		thread.done = true
		thread.cancel()
		if world.byScript[thread.script] == thread {
			delete(world.byScript, thread.script)
		}
		if thread.stop != nil {
			suspended = append(suspended, thread)
		}
		thread.listeners, thread.playing = nil, nil
		thread.question = nil
	}
	clear(world.threads[len(kept):])
	world.threads = kept
	for _, thread := range suspended {
		world.stopThread(thread)
		thread.stop, thread.next = nil, nil
	}
	world.updateQuestion()
}

func (world *World) stopThread(thread *Thread) {
	world.current = thread
	defer func() { world.current = nil }()
	thread.stop()
}

func (world *World) KeyDown(key string) {
	if world.Exited {
		return
	}
	key = normalizeKey(key)
	if world.Keys[key] {
		return
	}
	world.Keys[key] = true
	world.dispatch("key", key, nil, false, false)
}

func (world *World) Click(target *Target) {
	if target != nil && slices.Contains(world.Targets, target) {
		world.dispatch("click", "", target, true, false)
	}
}

func (key scriptKey) control() bool {
	return key.target != nil && !key.target.IsClone() && (key.target.Controller || key.target.Scripts[key.index].Control)
}

func (world *World) canRun(key scriptKey) bool {
	return !world.Exited && ((!world.Paused && !world.Stopped) || key.control())
}

func (world *World) dispatch(event, arg string, only *Target, restart, collect bool) []*Thread {
	var listeners []*Thread
	if world.Exited || world.Failure != nil {
		return nil
	}
	for _, target := range world.Targets {
		if only != nil && only != target {
			continue
		}
		for index, script := range target.Scripts {
			if script.Run == nil || script.Event != event || !matchEvent(event, script.Arg, arg) {
				continue
			}
			key := scriptKey{target, index}
			if (world.Stopped || world.Paused && (event == "key" || event == "click")) && !key.control() {
				continue
			}
			thread := world.startScript(key, restart)
			if collect && thread != nil {
				listeners = append(listeners, thread)
			}
		}
	}
	return listeners
}

func (world *World) startScript(key scriptKey, restart bool) *Thread {
	if previous := world.byScript[key]; previous != nil && !previous.done && !previous.cancelled {
		if !restart {
			return nil
		}
		previous.cancelled = true
	}
	ctx, cancel := context.WithCancel(world.ctx)
	thread := &Thread{World: world, Self: key.target, script: key, ctx: ctx, cancel: cancel}
	world.threads = append(world.threads, thread)
	world.byScript[key] = thread
	return thread
}

func (world *World) registerTimerHats(target *Target) {
	for index, script := range target.Scripts {
		if script.Event == "timer" && script.Run != nil && script.Threshold != nil {
			world.timerScripts = append(world.timerScripts, scriptKey{target, index})
		}
	}
}

func (world *World) checkTimerHats() {
	if world.Stopped {
		return
	}
	for _, key := range world.timerScripts {
		if !world.canRun(key) {
			continue
		}
		thread := Thread{World: world, Self: key.target, script: key}
		above := world.timerAbove(&thread)
		if above && !world.timerHats[key] {
			world.startScript(key, false)
		}
		world.timerHats[key] = above
	}
}

func (world *World) timerAbove(thread *Thread) bool {
	defer func() {
		if cause := recover(); cause != nil {
			world.fail(thread, cause)
		}
	}()
	return thread.Timer() > thread.Self.Scripts[thread.script.index].Threshold(thread)
}

func (world *World) resetTimer() {
	world.timerStart, world.controlStart = world.gameFrame, world.controlFrame
}

func (world *World) stopSounds() {
	world.soundGeneration++
	if world.OnStopSounds != nil {
		world.OnStopSounds()
	}
}
