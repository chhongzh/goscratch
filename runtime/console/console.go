package console

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	rt "github.com/chhongzh/goscratch/runtime"
)

func Run(project *rt.Project, _ fs.FS) error {
	return run(project, os.Stdin, os.Stdout)
}

type answer struct {
	question uint64
	text     string
	err      error
}

func readAnswers(input io.Reader, requests <-chan uint64, answers chan<- answer, done <-chan struct{}) {
	reader := bufio.NewReader(input)
	for {
		var question uint64
		select {
		case <-done:
			return
		case question = <-requests:
		}
		text, err := reader.ReadString('\n')
		if strings.HasSuffix(text, "\n") {
			text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
		}
		select {
		case answers <- answer{question, text, err}:
		case <-done:
			return
		}
		if err != nil {
			return
		}
	}
}

func run(project *rt.Project, input io.Reader, output io.Writer) error {
	world := rt.New(project)
	defer world.Close()
	var outputErr error
	write := func(text string) {
		if outputErr == nil {
			_, outputErr = fmt.Fprintln(output, text)
		}
	}
	world.OnSay = func(_ *rt.Target, text string, _ bool) {
		if text != "" {
			write(text)
		}
	}
	world.OnAsk = func(_ *rt.Target, text string) { write(text) }
	world.GreenFlag()
	ticker := time.NewTicker(time.Second / time.Duration(world.TickRate))
	defer ticker.Stop()
	done := make(chan struct{})
	defer close(done)
	var requests chan uint64
	var answers chan answer
	var reading, answered, atEOF bool
	for active := world.Tick(); active && !world.Exited && !world.Stopped && outputErr == nil; {
		if world.Asking && !reading && !answered {
			if atEOF {
				return nil
			}
			if requests == nil {
				requests, answers = make(chan uint64, 1), make(chan answer, 1)
				go readAnswers(input, requests, answers, done)
			}
			requests <- world.QuestionID
			reading = true
		}
		select {
		case response := <-answers:
			reading = false
			if response.err != nil && response.err != io.EOF {
				return response.err
			}
			atEOF = response.err == io.EOF
			if world.Asking && response.question == world.QuestionID {
				if atEOF && response.text == "" {
					return nil
				}
				world.Submit(response.text)
				answered = true
			}
		case <-ticker.C:
			active = world.Tick()
			answered = false
		}
	}
	return outputErr
}
