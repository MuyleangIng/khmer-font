package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"khmer-font/internal/khmer"
	"khmer-font/internal/screen"

	"golang.org/x/term"
)

// frame is how long to collect output before drawing.
const frame = 4 * time.Millisecond

// child is the program running inside the converter.
type child interface {
	io.ReadWriter
	Resize(cols, rows int) error
	Wait() (code int, err error) // returns when the program ends
	Close() error
	Hangup()
	busy() bool // a shell inside runs a program
	program() string
	folder() string // where the shell or program in front works, or ""
}

// windowSize waits a moment for programs that open a terminal first and size it later.
func windowSize() (cols, rows int, err error) {
	for try := 0; try < 10; try++ {
		if cols, rows, err = term.GetSize(int(os.Stdout.Fd())); err != nil || cols > 1 && rows > 0 {
			return cols, rows, err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return 80, 24, nil // watchSize corrects it as soon as the real size is known
}

// run starts a command, or the user's shell, with its Khmer joined.
func run(args []string) (int, error) {
	if inside() {
		return 1, errors.New("Khmer joining is already on in this window")
	}
	if name := cannotDraw(os.Getenv); name != "" {
		return 1, fmt.Errorf("%s cannot show the Khmer font. Try GNOME Terminal, Konsole, kitty or Alacritty", name)
	}
	cols, rows, err := windowSize()
	if err != nil || !term.IsTerminal(int(os.Stdin.Fd())) {
		return 1, errors.New("run needs a terminal window")
	}
	atPrompt := len(args) == 0 // a shell that waits for commands, not one program
	if atPrompt {
		args = shell()
	}
	widths := os.Getenv("KHMER_FONT_WIDTHS")
	if widths == "" {
		widths = consoleWidths()
	}
	place := newFront()
	inner, err := startChild(args, cols, rows)
	if err != nil {
		return 1, err
	}
	defer inner.Close()
	restore, err := rawTerminal()
	if err != nil {
		return 1, err
	}
	defer restore()

	var mu sync.Mutex
	s := screen.New(cols, rows, widths)
	s.Reply = func(answer string) { go inner.Write([]byte(answer)) }
	fmt.Print(strings.Repeat("\n", rows-1) + "\x1b[H") // start on an empty screen, keep the old one in scrollback

	stop := watchSize(func() {
		c, r, err := term.GetSize(int(os.Stdout.Fd()))
		mu.Lock()
		defer mu.Unlock()
		if err != nil || c < 2 || r < 1 || c == cols && r == rows {
			return
		}
		cols, rows = c, r
		s.Resize(c, r)
		s.Flush()
		os.Stdout.Write(s.Take())
		inner.Resize(c, r)
	})
	defer stop()

	place.begin()
	marks := promptMarks(os.Getenv)
	busy := true
	check := func(prompt bool) {
		now := !atPrompt || inner.busy()
		if now == busy && !(prompt && !now) {
			if now {
				place.follow(inner.program)
			}
			return
		}
		busy = now
		place.show(busy, inner.program)
		if marks {
			mu.Lock()
			os.Stdout.WriteString(promptMark(busy))
			mu.Unlock()
		}
	}
	look := time.NewTicker(300 * time.Millisecond)
	defer look.Stop()

	go func() {
		buf := make([]byte, 32<<10)
		var rest []byte
		var paste khmer.Decoder
		for {
			n, err := readKeys(buf)
			if n > 0 {
				mu.Lock()
				var data []byte
				data, rest = translateInput(append(rest, buf[:n]...), s, &paste)
				mu.Unlock()
				inner.Write(data)
			}
			if err != nil && !movedBehind(err) {
				inner.Hangup() // the window is gone
				return
			}
		}
	}()

	chunks := make(chan []byte, 16)
	go func() {
		defer close(chunks)
		for {
			buf := make([]byte, 64<<10)
			n, err := inner.Read(buf)
			if n > 0 {
				chunks <- buf[:n]
			}
			if err != nil {
				return
			}
		}
	}()
	type end struct {
		code int
		err  error
	}
	exited := make(chan end, 1)
	go func() {
		code, err := inner.Wait()
		exited <- end{code, err}
	}()

	draw := func(data []byte) {
		mu.Lock()
		defer mu.Unlock()
		s.Write(data)
		if data == nil {
			s.Flush()
		}
		os.Stdout.Write(s.Take())
	}
	timer := time.NewTimer(time.Hour)
	var result end
	var giveUp <-chan time.Time
	for open := true; open; {
		select {
		case data, ok := <-chunks:
			if !ok {
				if giveUp == nil {
					result = <-exited
				}
				open = false
				break
			}
			draw(data)
			timer.Reset(frame)
			if giveUp != nil { // still printing its last lines
				giveUp = time.After(200 * time.Millisecond)
			}
		case <-timer.C:
			draw(nil)
			mu.Lock()
			prompt := s.PromptShown()
			mu.Unlock()
			check(prompt)
		case <-look.C:
			check(false)
			// Terminals open new tabs and splits in our folder, so go where the user is.
			if dir := inner.folder(); dir != "" {
				os.Chdir(dir)
			}
		case result = <-exited: // a background job may keep the output open
			giveUp = time.After(200 * time.Millisecond)
			exited = nil
		case <-giveUp:
			open = false
		}
	}
	draw(nil)
	fmt.Print("\x1b[0m\x1b[?25h\x1b[?2004l\r\n")
	return result.code, result.err
}

// promptMarks reports whether the terminal decides by prompt marks if it may close.
func promptMarks(env func(string) string) bool {
	return env("TMUX") == "" && (env("TERM_PROGRAM") == "ghostty" || env("KITTY_WINDOW_ID") != "")
}

// promptMark tells such a terminal that a program starts, or that the shell waits.
func promptMark(busy bool) string {
	if busy {
		return "\x1b]133;C\x1b\\"
	}
	return "\x1b]133;A;redraw=0\x1b\\"
}

var mouse = regexp.MustCompile(`\x1b\[<(\d+);(\d+);(\d+)([Mm])`)

// translateInput repairs pasted pieces and moves mouse clicks to the program's columns.
// It returns an unfinished character at the end so it can join the next read.
func translateInput(data []byte, s *screen.Screen, paste *khmer.Decoder) (ready, rest []byte) {
	for i := 1; i <= 3 && i <= len(data); i++ {
		if b := data[len(data)-i]; utf8.RuneStart(b) {
			if b >= 0xC0 && !utf8.FullRune(data[len(data)-i:]) {
				rest = bytes.Clone(data[len(data)-i:])
				data = data[:len(data)-i]
			}
			break
		}
	}
	if bytes.IndexByte(data, 0xF4) >= 0 {
		data = []byte(paste.Decode(string(data)))
	} else if len(data) > 0 {
		*paste = khmer.Decoder{} // other input came in between
	}
	return mouse.ReplaceAllFunc(data, func(m []byte) []byte {
		p := mouse.FindSubmatch(m)
		x, _ := strconv.Atoi(string(p[2]))
		y, _ := strconv.Atoi(string(p[3]))
		x, y = s.Locate(x-1, y-1)
		return fmt.Appendf(nil, "\x1b[<%s;%d;%d%s", p[1], x+1, y+1, p[4])
	}), rest
}

func fixClipboard() error {
	text, err := readClipboard()
	if err != nil {
		return fmt.Errorf("cannot read the clipboard: %w", err)
	}
	fixed := khmer.DecodeCopied(text)
	if fixed == text {
		fmt.Println("Nothing to repair in the clipboard.")
		return nil
	}
	if err := writeClipboard(fixed); err != nil {
		return fmt.Errorf("cannot write the clipboard: %w", err)
	}
	fmt.Println("Repaired:", joined(fixed))
	return nil
}

// filter runs a clipboard program.
func filter(input string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	return string(out), err
}
