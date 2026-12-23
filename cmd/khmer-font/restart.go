package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/term"
)

// guide tells how to restart one terminal program.
type guide struct {
	name  string
	steps []string
	extra string // one more hint, for programs that need or may need it
}

const addFontHint = "If you see boxes, add the font \"" + family + "\" after your own font in its settings."

// detect finds the terminal program from the variables it sets.
func detect(env func(string) string, system string) guide {
	quit := "Press Cmd+Q. Closing the window is not enough."
	if system != "darwin" {
		quit = "Close all of its windows."
	}
	again := func(name string) []string { return []string{quit, "Open " + name + " again."} }
	editor := []string{quit, "Open it again and open a new terminal in it."}
	program := env("TERM_PROGRAM")
	switch {
	case env("SSH_CONNECTION") != "":
		return guide{"the terminal on your own computer", []string{
			"Install khmer-font on your own computer too. The font must be there, not on this server.",
			"Quit the terminal on your computer and open it again."}, ""}
	case program == "tmux" || env("TMUX") != "":
		return guide{"tmux and your terminal", []string{
			"Save your work. Then type: tmux kill-server",
			"Quit your terminal program completely.", "Open it again."}, ""}
	case env("TERMINAL_EMULATOR") == "JetBrains-JediTerm":
		return guide{"your JetBrains editor", editor, addFontHint}
	case program == "vscode":
		return guide{"VS Code", editor, "Cursor, Windsurf and similar editors: " + strings.ToLower(addFontHint[:1]) + addFontHint[1:]}
	case program == "Apple_Terminal":
		return guide{"Terminal", again("Terminal"), ""}
	case env("WT_SESSION") != "":
		return guide{"Windows Terminal", []string{"Close all Windows Terminal windows.", "Open Windows Terminal again.",
			"Choose PowerShell, or \"Khmer\" in the ˅ menu next to the tabs."}, ""}
	case program == "iTerm.app":
		return guide{"iTerm2", again("iTerm2"), addFontHint}
	case program == "ghostty":
		return guide{"Ghostty", again("Ghostty"), "If you see boxes, add this line to its config: font-family = " + family}
	case program == "WezTerm":
		return guide{"WezTerm", again("WezTerm"), addFontHint + "\n  To close windows without a question, add 'khmer-font' to skip_close_confirmation_for_processes_named."}
	case program == "WarpTerminal":
		return guide{"Warp", again("Warp"), addFontHint}
	case env("KITTY_WINDOW_ID") != "":
		return guide{"kitty", again("kitty"), "If you see boxes, add this line to kitty.conf: symbol_map U+100000-U+10FFFD " + family}
	case env("ALACRITTY_WINDOW_ID") != "":
		return guide{"Alacritty", again("Alacritty"), addFontHint}
	case env("KONSOLE_VERSION") != "":
		return guide{"Konsole", again("Konsole"), addFontHint}
	case env("VTE_VERSION") != "":
		return guide{"your terminal", []string{"Close all of its windows.", "Open it again."}, addFontHint}
	case cannotDraw(env) != "":
		return guide{"with another terminal", []string{cannotDraw(env) + " cannot show the Khmer font.",
			"Open another terminal, for example GNOME Terminal, Konsole, kitty or Alacritty."}, ""}
	case system == "windows":
		return guide{"your terminal", []string{"Close this window.", "Open Windows Terminal. Khmer cannot join in the old console window.",
			"No Windows Terminal? Get it free from the Microsoft Store."}, ""}
	}
	return guide{"your terminal", []string{"Quit your terminal program completely, not only this window.", "Open it again."}, addFontHint}
}

// cannotDraw names a terminal that can use only one font, where our pieces would be boxes.
func cannotDraw(env func(string) string) string {
	switch {
	case env("TERM") == "linux":
		return "The Linux text console"
	case env("TERM") == "dumb":
		return "This terminal"
	case env("XTERM_VERSION") != "" && env("TERM_PROGRAM") == "" && env("VTE_VERSION") == "" && env("KONSOLE_VERSION") == "" &&
		env("KITTY_WINDOW_ID") == "" && env("ALACRITTY_WINDOW_ID") == "":
		return "xterm"
	}
	return ""
}

// paint colors text when the output is a terminal.
func paint(code, text string) string {
	if os.Getenv("NO_COLOR") != "" || !term.IsTerminal(int(os.Stdout.Fd())) {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func done(text string) { fmt.Println(paint("1;32", "✓") + " " + text) }

// showRestart is the last thing a user sees after a change that needs a restart.
func showRestart(change, news string) {
	g := detect(os.Getenv, runtime.GOOS)
	showSteps(change, news, g, append(g.steps, "Check it with: "+paint("1;36", "khmer-font preview")))
	if g.extra != "" {
		fmt.Printf("  %s\n\n", paint("2", g.extra))
	}
	defer offerRestart(g.name)
	fmt.Printf("  Change font or size   %s\n  Something is wrong?   %s\n  Remove everything     %s\n\n",
		paint("1;36", "khmer-font"), paint("1;36", "khmer-font report"), paint("1;36", "khmer-font uninstall"))
}

// offerRestart lets the user restart the terminal with one key, where that is safe.
func offerRestart(name string) {
	if !canReopen() || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return
	}
	i, err := choose("Restart "+name+" now?", 0, "Yes, close all its windows and open it again", "Later, I will do it myself")
	if err != nil || i != 0 {
		return
	}
	if err := reopen(); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(paint("1;36", "Restarting "+name+"..."))
	fmt.Println("If it asks about running programs, save your work first, then confirm.")
}

// showRemoved is the last thing a user sees after uninstalling.
func showRemoved() {
	g := detect(os.Getenv, runtime.GOOS)
	if os.Getenv("SSH_CONNECTION") != "" {
		g = guide{"this connection", []string{"Type exit to leave this server.", "Connect to it again."}, ""}
	}
	showSteps("khmer-font is removed: the program, its fonts and its settings", "", g, g.steps)
	defer offerRestart(g.name)
	fmt.Printf("  Until then this window can show boxes instead of Khmer.\n  Tell us what went wrong: %s\n\n", issues)
}

func showSteps(change, news string, g guide, steps []string) {
	fmt.Println()
	done(paint("1", change))
	if news != "" {
		fmt.Printf("  What is new: %s\n", paint("36", news))
	}
	fmt.Printf("\n%s %s\n", paint("1;30;43", " LAST STEP "), paint("1;33", "Restart "+g.name))
	fmt.Printf("%s\n\n", joined("សូមបិទកម្មវិធីនេះទាំងស្រុង រួចបើកវាឡើងវិញ"))
	for i, step := range steps {
		fmt.Printf("  %s  %s\n", paint("1;33", fmt.Sprint(i+1)), step)
	}
	fmt.Println()
}

const issues = "https://github.com/MuyleangIng/khmer-font/issues"

// report prints what we need to know about a problem. It sends nothing and holds no names,
// folders or text of the user.
func (a *app) report() {
	name := func(path string) string { return filepath.Base(filepath.ToSlash(path)) }
	shellName := name(os.Getenv("SHELL"))
	if runtime.GOOS == "windows" {
		shellName = name(shell()[0])
	}
	widths := consoleWidths()
	if widths == "" {
		widths = "normal"
	}
	source := "Google Fonts"
	fontName := a.Font
	if a.Own {
		source, fontName = "own file", "(own font)"
	}
	fmt.Printf("Copy the lines below into a new report. Nothing is sent by itself.\n%s/new\n\n", issues)
	fmt.Printf("version:   %s\nsystem:    %s %s\nterminal:  %s\nshell:     %s\nfont:      %s, %s, %s\ninstalled: %t\nautomatic: %t\nin here:   %t\nwidths:    %s\ntest:      ",
		version, runtime.GOOS, runtime.GOARCH, detect(os.Getenv, runtime.GOOS).name, shellName, fontName, source, a.Size,
		a.installed(), a.On, inside(), widths)
	fmt.Println(joined("ខ្មែរ ស្ត្រី ភ្នំពេញ") + " |")
	fmt.Println("\nPlease add a screenshot, and tell us what you typed and what you expected.")
}
