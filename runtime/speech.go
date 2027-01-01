package runtime

import "slices"

type question struct {
	thread *Thread
	text   string
}

func (thread *Thread) Ask(text string) {
	if thread.World.current != thread || thread.cancelled {
		return
	}
	request := &question{thread: thread, text: text}
	thread.question = request
	thread.World.questions = append(thread.World.questions, request)
	thread.World.updateQuestion()
	thread.suspend()
}

func (world *World) Submit(answer string) {
	request := world.activeQuestion
	if request == nil {
		return
	}
	world.Answer = answer
	request.thread.question = nil
	world.updateQuestion()
}

func (world *World) updateQuestion() {
	world.questions = slices.DeleteFunc(world.questions, func(request *question) bool {
		thread := request.thread
		return thread.cancelled || thread.done || thread.question != request
	})
	var next *question
	for _, request := range world.questions {
		if world.canRun(request.thread.script) {
			next = request
			break
		}
	}
	if next == world.activeQuestion {
		return
	}
	world.activeQuestion = next
	world.Asking = next != nil
	if next == nil {
		world.Question, world.QuestionTarget = "", nil
		return
	}
	world.Question, world.QuestionTarget = next.text, next.thread.Self
	world.QuestionID++
	if world.OnAsk != nil {
		world.OnAsk(world.QuestionTarget, world.Question)
	}
}

func (thread *Thread) Say(message string, think bool) {
	thread.World.say(thread.Self, message, think)
}

func (world *World) say(target *Target, message string, think bool) {
	target.Speech, target.Thinking = message, think && message != ""
	target.speechVersion++
	if world.OnSay != nil {
		world.OnSay(target, message, target.Thinking)
	}
}

func (thread *Thread) SayFor(message string, seconds float64, think bool) {
	thread.Say(message, think)
	version := thread.Self.speechVersion
	defer func() {
		if thread.Self.speechVersion == version && thread.Self.Speech != "" {
			thread.Say("", false)
		}
	}()
	thread.Wait(seconds)
}
