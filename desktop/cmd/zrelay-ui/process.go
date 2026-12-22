package main

import (
	"io"
	"os"
	"os/exec"
)

// launch runs the engine and gives its standard input back at once. The rest
// happens aside, because Windows can check a program for seconds before it
// starts. Closing the input ends the engine, also one that has yet to start.
// The last event is one of phaseMissing, phaseFailed and phaseExited.
func launch(cmd *exec.Cmd, before func(), report func(status)) (io.WriteCloser, error) {
	theirs, input, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdin = theirs
	go func() {
		before()
		output, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		theirs.Close()
		if err != nil {
			input.Close()
			report(status{state: phaseMissing})
			return
		}
		failed := readEvents(output, report)
		// The engine also has to end if its events cannot be read.
		input.Close()
		output.Close()
		if err := cmd.Wait(); err != nil || failed != nil {
			report(status{state: phaseFailed})
		} else {
			report(status{state: phaseExited})
		}
	}()
	return input, nil
}
