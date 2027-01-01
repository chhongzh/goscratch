package main

import (
	"fmt"
	"os"
	"os/exec"

	_ "github.com/chhongzh/goscratch/codegen/pen"
)

func main() {
	if err := runCLI(os.Args[1:]); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() > 0 {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "goscratch:", err)
		os.Exit(1)
	}
}
