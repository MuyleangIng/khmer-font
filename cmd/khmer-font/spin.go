package main

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"golang.org/x/term"
)

// working shows a moving sign while a step runs, and a check mark when it is done.
func working(text string, step func() error) error {
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		err := step()
		if err == nil {
			done(text)
		}
		return err
	}
	frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	if runtime.GOOS == "windows" { // its older fonts lack those signs
		frames = []rune(`|/-\`)
	}
	finished := make(chan error, 1)
	go func() { finished <- step() }()
	fmt.Print("\x1b[?25l")
	defer fmt.Print("\x1b[?25h")
	for i := 0; ; i++ {
		fmt.Printf("\r\x1b[K%s %s", paint("1;36", string(frames[i%len(frames)])), text)
		select {
		case err := <-finished:
			fmt.Print("\r\x1b[K")
			if err == nil {
				done(text)
			}
			return err
		case <-time.After(80 * time.Millisecond):
		}
	}
}
