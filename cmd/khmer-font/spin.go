package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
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

// loading shows how much of a download has arrived.
func loading(text string, step func(progress func(done, total int64)) error) error {
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return working(text, func() error { return step(nil) })
	}
	const width = 24
	full, empty := "█", "░"
	if runtime.GOOS == "windows" {
		full, empty = "#", "-"
	}
	size := ""
	show := func(now, total int64) {
		mb := func(n int64) string { return fmt.Sprintf("%.1f", float64(n)/1e6) }
		size = mb(now) + " MB"
		if total <= 0 {
			fmt.Printf("\r\x1b[K%s %s  %s", paint("1;36", "↓"), text, size)
			return
		}
		n := int(min(now, total) * width / total)
		fmt.Printf("\r\x1b[K%s %s  %s%s %3d%%  %s of %s MB", paint("1;36", "↓"), text, paint("36", strings.Repeat(full, n)),
			paint("2", strings.Repeat(empty, width-n)), min(now, total)*100/total, mb(now), mb(total))
	}
	fmt.Printf("\x1b[?25l\r\x1b[K%s %s  connecting...", paint("1;36", "↓"), text)
	defer fmt.Print("\x1b[?25h")
	err := step(show)
	fmt.Print("\r\x1b[K")
	if err == nil {
		done(text + "  " + paint("2", size))
	}
	return err
}
