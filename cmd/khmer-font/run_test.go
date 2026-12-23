package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"khmer-font/internal/khmer"
)

// The test program plays three parts: the tests, khmer-font itself, and a small program
// that runs inside khmer-font.
func TestMain(m *testing.M) {
	switch os.Getenv("KHMER_FONT_TEST") {
	case "outer": // a shell in between started us
		if len(os.Args) > 1 && os.Args[1] == "start" {
			os.Unsetenv(insideKey)
			main()
		}
		os.Exit(m.Run())
	case "converter":
		os.Unsetenv(insideKey)
		os.Setenv("KHMER_FONT_TEST", "program")
		main()
	case "program":
		testProgram()
	default:
		os.Exit(m.Run())
	}
}

func testProgram() {
	switch os.Args[1] {
	case "print":
		fmt.Println("ខ្មែរ ស្ត្រី abc")
		os.Exit(7)
	case "measure":
		measure()
	case "ask":
		fmt.Print("name? ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		fmt.Printf("hello [%s] %d\n", strings.TrimSpace(line), len([]rune(strings.TrimSpace(line))))
	}
	os.Exit(0)
}

// session runs khmer-font in a real terminal session and returns all it drew.
func session(t *testing.T, keys map[string]string, args ...string) (drawn string, code int) {
	t.Helper()
	return sizedSession(t, 80, 24, keys, args...)
}

func sizedSession(t *testing.T, cols, rows int, keys map[string]string, args ...string) (drawn string, code int) {
	t.Helper()
	self, err := os.Executable()
	must(t, err)
	t.Setenv("KHMER_FONT_TEST", "converter")
	t.Setenv("TERM", "xterm-256color")
	c, err := startChild(append([]string{self, "run", self}, args...), cols, rows)
	must(t, err)
	output := make(chan string, 64)
	go func() {
		defer close(output)
		buf := make([]byte, 8192)
		for {
			n, err := c.Read(buf)
			output <- string(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	ended := make(chan int, 1)
	go func() {
		code, _ := c.Wait()
		ended <- code
	}()
	limit := time.After(20 * time.Second)
	var finish <-chan time.Time
	for {
		select {
		case part, ok := <-output:
			if !ok {
				output = nil
				if finish != nil {
					return drawn, code
				}
				continue
			}
			if strings.Contains(part, "\x1b[c") || strings.Contains(part, "\x1b[0c") { // Windows waits for this answer
				c.Write([]byte("\x1b[?62c"))
			}
			drawn += part
			for wait, text := range keys {
				if strings.Contains(drawn, wait) {
					delete(keys, wait)
					_, err := c.Write([]byte(text))
					must(t, err)
				}
			}
		case code = <-ended:
			finish = time.After(time.Second)
		case <-finish:
			c.Close()
			return drawn, code
		case <-limit:
			c.Close()
			t.Fatalf("no end after 20 seconds, drawn so far: %q", drawn)
		}
	}
}

func TestSessionJoinsKhmer(t *testing.T) {
	drawn, code := session(t, nil, "print")
	t.Logf("drawn: %q", drawn)
	if want := string(khmer.Pieces([]rune("ខ្មែ"))); !strings.Contains(drawn, want) {
		t.Error("ខ្មែ was not joined")
	}
	for _, r := range drawn {
		if khmer.Is(r) {
			t.Fatalf("%U reached the terminal unjoined", r)
		}
	}
	if code != 7 {
		t.Errorf("exit code %d, want 7", code)
	}
}

func TestSessionTyping(t *testing.T) {
	// The typed text holds one drawn piece, as if it was copied from the terminal.
	typed := "សួស្តី" + string(khmer.Pieces([]rune("ខ្មែ"))) + "\r"
	drawn, code := session(t, map[string]string{"name?": typed}, "ask")
	t.Logf("drawn: %q", drawn)
	if plain := khmer.Decode(drawn); !strings.Contains(plain, "hello") || !strings.Contains(plain, " 10") {
		t.Errorf("the program did not get 10 characters: %q", plain)
	}
	if code != 0 {
		t.Errorf("exit code %d", code)
	}
}
