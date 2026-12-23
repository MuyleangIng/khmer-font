package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

func shell() []string {
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if path, err := exec.LookPath(name); err == nil {
			return []string{path, "-NoLogo"}
		}
	}
	return []string{"cmd.exe"}
}

// winChild is a program in a Windows pseudo console.
type winChild struct {
	console windows.Handle
	process windows.Handle
	in, out *os.File
	once    sync.Once
}

func startChild(args []string, cols, rows int) (child, error) {
	path, err := exec.LookPath(args[0])
	if err != nil {
		return nil, err
	}
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		return nil, err
	}
	c := &winChild{in: os.NewFile(uintptr(inWrite), "in"), out: os.NewFile(uintptr(outRead), "out")}
	err = windows.CreatePseudoConsole(coord(cols, rows), inRead, outWrite, 0, &c.console)
	windows.CloseHandle(inRead)
	windows.CloseHandle(outWrite)
	if err != nil {
		return nil, fmt.Errorf("Windows 10 version 1809 or newer is needed: %w", err)
	}
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attributes.Delete()
	// The attribute value is the console handle itself, not a pointer to it.
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE,
		*(*unsafe.Pointer)(unsafe.Pointer(&c.console)), unsafe.Sizeof(c.console)); err != nil {
		return nil, err
	}
	info := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	info.Cb = uint32(unsafe.Sizeof(info))
	info.Flags = windows.STARTF_USESTDHANDLES // empty handles: use the new console
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, args[1:]...)))
	if err != nil {
		return nil, err
	}
	for _, m := range marks("console") { // the child copies our environment
		name, value, _ := strings.Cut(m, "=")
		old, had := os.LookupEnv(name)
		os.Setenv(name, value)
		if had {
			defer os.Setenv(name, old)
		} else {
			defer os.Unsetenv(name)
		}
	}
	var process windows.ProcessInformation
	if err := windows.CreateProcess(nil, line, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, nil,
		&info.StartupInfo, &process); err != nil {
		c.Close()
		return nil, err
	}
	windows.CloseHandle(process.Thread)
	c.process = process.Process
	return c, nil
}

func coord(cols, rows int) windows.Coord { return windows.Coord{X: int16(cols), Y: int16(rows)} }

func (c *winChild) Read(b []byte) (int, error)  { return c.out.Read(b) }
func (c *winChild) Write(b []byte) (int, error) { return c.in.Write(b) }

func (c *winChild) Resize(cols, rows int) error {
	return windows.ResizePseudoConsole(c.console, coord(cols, rows))
}

func (c *winChild) Wait() (int, error) {
	if _, err := windows.WaitForSingleObject(c.process, windows.INFINITE); err != nil {
		return 1, err
	}
	var code uint32
	err := windows.GetExitCodeProcess(c.process, &code)
	go c.once.Do(func() { windows.ClosePseudoConsole(c.console) }) // sends the last output, then ends it
	return int(code), err
}

func (c *winChild) Close() error {
	go c.once.Do(func() { windows.ClosePseudoConsole(c.console) })
	c.in.Close()
	return c.out.Close()
}

func (c *winChild) Hangup() { c.Close() }

func rawTerminal() (restore func(), err error) {
	in, out := windows.Handle(os.Stdin.Fd()), windows.Handle(os.Stdout.Fd())
	var inMode, outMode uint32
	if err := windows.GetConsoleMode(in, &inMode); err != nil {
		return nil, err
	}
	if err := windows.GetConsoleMode(out, &outMode); err != nil {
		return nil, err
	}
	page, _ := windows.GetConsoleOutputCP()
	raw := inMode &^ (windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT)
	if err := windows.SetConsoleMode(in, raw|windows.ENABLE_VIRTUAL_TERMINAL_INPUT); err != nil {
		return nil, err
	}
	if err := windows.SetConsoleMode(out, outMode|windows.ENABLE_PROCESSED_OUTPUT|
		windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|windows.DISABLE_NEWLINE_AUTO_RETURN); err != nil {
		windows.SetConsoleMode(in, inMode)
		return nil, err
	}
	windows.SetConsoleOutputCP(65001) // UTF-8
	return func() {
		windows.SetConsoleMode(in, inMode)
		windows.SetConsoleMode(out, outMode)
		windows.SetConsoleOutputCP(page)
	}, nil
}

var half uint16 // first half of a character split between two reads

// readKeys reads the keyboard as UTF-8. os.Stdin would treat Ctrl+Z as the end.
func readKeys(buf []byte) (int, error) {
	wide := make([]uint16, len(buf)/4)
	var n uint32
	if err := windows.ReadConsole(windows.Handle(os.Stdin.Fd()), &wide[0], uint32(len(wide)), &n, nil); err != nil {
		return 0, err
	}
	wide = wide[:n]
	if half != 0 {
		wide, half = append([]uint16{half}, wide...), 0
	}
	if k := len(wide); k > 0 && wide[k-1] >= 0xD800 && wide[k-1] < 0xDC00 {
		wide, half = wide[:k-1], wide[k-1]
	}
	out := buf[:0]
	for _, r := range utf16.Decode(wide) {
		out = utf8.AppendRune(out, r)
	}
	return len(out), nil
}

func movedBehind(error) bool { return false }

func watchSize(changed func()) (stop func()) {
	t := time.NewTicker(200 * time.Millisecond) // Windows sends no signal
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-t.C:
				changed()
			case <-done:
				return
			}
		}
	}()
	return func() { t.Stop(); close(done) }
}

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	getClipboardData = user32.NewProc("GetClipboardData")
	setClipboardData = user32.NewProc("SetClipboardData")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
	copyMemory       = kernel32.NewProc("RtlMoveMemory")
	textLength       = kernel32.NewProc("lstrlenW")
)

const unicodeText = 13

func readClipboard() (string, error) {
	if ok, _, err := openClipboard.Call(0); ok == 0 {
		return "", err
	}
	defer closeClipboard.Call()
	h, _, _ := getClipboardData.Call(unicodeText)
	if h == 0 {
		return "", errors.New("it holds no text")
	}
	p, _, err := globalLock.Call(h)
	if p == 0 {
		return "", err
	}
	defer globalUnlock.Call(h)
	n, _, _ := textLength.Call(p)
	if n == 0 {
		return "", nil
	}
	text := make([]uint16, n)
	copyMemory.Call(uintptr(unsafe.Pointer(&text[0])), p, n*2)
	return windows.UTF16ToString(text), nil
}

func writeClipboard(s string) error {
	text, err := windows.UTF16FromString(s)
	if err != nil {
		return err
	}
	size := uintptr(len(text) * 2)
	h, _, err := globalAlloc.Call(2, size)
	if h == 0 {
		return err
	}
	p, _, err := globalLock.Call(h)
	if p == 0 {
		return err
	}
	copyMemory.Call(p, uintptr(unsafe.Pointer(&text[0])), size)
	globalUnlock.Call(h)
	if ok, _, err := openClipboard.Call(0); ok == 0 {
		return err
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()
	if ok, _, err := setClipboardData.Call(unicodeText, h); ok == 0 {
		return err
	}
	return nil
}

// Windows versions count Khmer signs differently, and every program inside sees that count.
// So we measure it once per Windows version: a hidden console runs "khmer-font widths".
func consoleWidths() string {
	v := windows.RtlGetVersion()
	home, _ := os.UserHomeDir()
	file := filepath.Join(dataDir(home), fmt.Sprintf("widths-%d", v.BuildNumber))
	if data, err := os.ReadFile(file); err == nil {
		return string(data)
	}
	rule := askConsole()
	if rule == "" {
		return "windows"
	}
	if os.MkdirAll(filepath.Dir(file), 0o755) == nil {
		os.WriteFile(file, []byte(rule), 0o644)
	}
	return rule
}

var answer = regexp.MustCompile(`widths=(\w+);`)

func askConsole() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	c, err := startChild([]string{self, "widths"}, 80, 25)
	if err != nil {
		return ""
	}
	defer c.Close()
	go c.Wait()
	found := make(chan string, 1)
	go func() {
		var all []byte
		buf := make([]byte, 4096)
		for {
			n, err := c.Read(buf)
			all = append(all, buf[:n]...)
			if bytes.Contains(buf[:n], []byte("\x1b[c")) { // some versions wait for this answer
				c.Write([]byte("\x1b[?62c"))
			}
			if m := answer.FindSubmatch(all); m != nil {
				found <- string(m[1])
				return
			}
			if err != nil {
				found <- ""
				return
			}
		}
	}()
	select {
	case rule := <-found:
		return rule
	case <-time.After(4 * time.Second):
		return ""
	}
}

func printWidths() {
	fmt.Printf("widths=%s;", measureWidths(windows.Handle(os.Stdout.Fd())))
}

func measureWidths(out windows.Handle) string {
	windows.SetConsoleOutputCP(65001)
	switch {
	case cursorAfter(out, "កិ") > 1:
		return "windows" // every sign takes a column
	case cursorAfter(out, "កា") > 1:
		return "linux"
	}
	return "mac"
}

// cursorAfter prints text at the start of the line and returns the cursor column.
func cursorAfter(out windows.Handle, text string) int {
	fmt.Print("\r" + text)
	var info windows.ConsoleScreenBufferInfo
	windows.GetConsoleScreenBufferInfo(out, &info)
	fmt.Print("\r        \r")
	return int(info.CursorPosition.X)
}

// folder is unknown here: Windows Terminal is told by the shell itself.
func (c *winChild) folder() string { return "" }
