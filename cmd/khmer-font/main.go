// Command khmer-font makes Khmer readable in terminals that cannot join its letters.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"khmer-font/internal/khmer"
)

const usage = `khmer-font: joined Khmer in your terminal

  khmer-font                  open the menu
  khmer-font font [name]      choose a font, for example: khmer-font font Battambang
  khmer-font list             show all fonts by name
  khmer-font search [text]    search all Khmer fonts on Google Fonts
  khmer-font add FILE [BOLD]  use your own TTF or OTF font
  khmer-font size [size]      small, normal or large Khmer letters
  khmer-font preview [text]   see the current font
  khmer-font on | off         join Khmer in every new window, or not
  khmer-font run [command]    join Khmer in this window only
  khmer-font copy             repair Khmer text you copied with the mouse
  khmer-font copy --auto on   select text in a terminal to copy it, with Khmer repaired
  khmer-font decode           repair text from a pipe or file: khmer-font decode < file
  khmer-font status           show your choices
  khmer-font report           get help: what to send when something is wrong
  khmer-font update           get the newest version
  khmer-font uninstall        remove everything
  khmer-font licenses         show the licenses of the fonts inside
`

func main() {
	code, err := dispatch(os.Args[1:])
	if err != nil && !errors.Is(err, errStopped) {
		fmt.Fprintf(os.Stderr, "\n✗ %v\n  Need help? Type: khmer-font report\n\n", err)
		code = max(code, 1)
	}
	os.Exit(code)
}

func dispatch(args []string) (int, error) {
	command, rest := "", args
	if len(args) > 0 {
		command, rest = args[0], args[1:]
	}
	text := strings.Join(rest, " ")
	switch command { // these work without any setup
	case "run":
		return run(rest)
	case "start":
		return start(rest)
	case "guard": // see guard_darwin.go
		runGuard(rest)
		return 0, nil
	case "widths": // used by consoleWidths
		printWidths()
		return 0, nil
	case "decode":
		return 0, decode()
	case "copy":
		if len(rest) == 0 {
			return 0, fixClipboard()
		}
		a, err := open()
		if err != nil {
			return 1, err
		}
		return 0, a.copyCommand(rest)
	case "version", "--version":
		fmt.Println(version)
		return 0, nil
	case "licenses":
		licenses()
		return 0, nil
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0, nil
	}
	a, err := open()
	if err != nil {
		return 1, err
	}
	switch command {
	case "":
		return 0, a.homeMenu()
	case "setup":
		ready := readyText
		if text == "--updated" {
			ready = "khmer-font is updated to " + version
		}
		return 0, a.setup(text == "", ready)
	case "uninstall", "reset":
		return 0, a.uninstall(text != "--yes")
	case "update":
		return 0, a.update()
	case "status":
		a.status()
		return 0, nil
	case "list", "fonts":
		a.list()
		return 0, nil
	case "report":
		a.report()
		return 0, nil
	case "preview", "show":
		a.preview(text)
		return 0, nil
	case "font", "search", "add", "size", "on", "off":
	default:
		return 2, fmt.Errorf("there is no command %q. See all commands with: khmer-font help", command)
	}
	if !a.installed() {
		if err := a.setup(false, readyText); err != nil {
			return 1, err
		}
	}
	switch command {
	case "font":
		return 0, a.font(text)
	case "search":
		return 0, a.search(text)
	case "add":
		return 0, a.add(rest)
	case "size":
		return 0, a.size(text)
	}
	return 0, a.toggle(command == "on")
}

func decode() error {
	in, out := bufio.NewReader(os.Stdin), bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for {
		line, err := in.ReadString('\n')
		out.WriteString(khmer.DecodeCopied(line))
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

// joined converts one text without tracking a screen.
func joined(s string) string {
	if inside() {
		return s // the converter around us does it
	}
	text, out := []rune(s), []rune{}
	for len(text) > 0 {
		n := khmer.Next(text)
		if khmer.Is(text[0]) {
			out = append(out, khmer.Pieces(text[:n])...)
		} else {
			out = append(out, text[:n]...)
		}
		text = text[n:]
	}
	return string(out)
}
