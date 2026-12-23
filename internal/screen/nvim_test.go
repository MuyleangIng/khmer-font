//go:build !windows

package screen

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"khmer-font/internal/khmer"
	"khmer-font/internal/nvim"

	"github.com/creack/pty"
)

// editor is a real Neovim whose terminal is the converter.
type editor struct {
	t      *testing.T
	s      *Screen
	mu     sync.Mutex
	tty    *os.File
	socket string
	last   time.Time       // of the last output
	raw    strings.Builder // what Neovim sent since the last keys
}

var modeQuestion = regexp.MustCompile(`\x1b\[\?(\d+)\$p`)

// startEditor runs Neovim. modes are the private modes the real terminal says it knows.
func startEditor(t *testing.T, cols, rows int, modes string, args ...string) *editor {
	t.Helper()
	path, err := exec.LookPath("nvim")
	if err != nil {
		t.Skip("Neovim is not installed")
	}
	if exec.Command(path, "--clean", "--headless", "-c", "if !has('nvim-0.11') | cquit | endif", "-c", "quit").Run() != nil {
		t.Skip("this Neovim is too old")
	}
	dir, err := os.MkdirTemp("/tmp", "khmer-nvim") // socket paths must be short
	if err != nil {
		t.Fatal(err)
	}
	e := &editor{t: t, s: New(cols, rows, "mac"), socket: filepath.Join(dir, "s")}
	cmd := exec.Command(path, append([]string{"--clean", "-n", "--cmd", "set ttimeoutlen=1", "--listen", e.socket}, args...)...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor", "LANG=en_US.UTF-8", "NVIM=", "TMUX=", "TERM_PROGRAM="+terminal(modes))
	e.tty, err = pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		e.tty.Close()
		os.RemoveAll(dir)
	})
	answer := func(text string) { go e.tty.Write([]byte(text)) }
	e.s.Reply = answer
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, err := e.tty.Read(buf)
			if err != nil {
				return
			}
			e.mu.Lock()
			e.s.Write(buf[:n])
			e.s.Flush()
			out := string(e.s.Take())
			e.raw.Write(buf[:n])
			e.last = time.Now()
			e.mu.Unlock()
			for _, m := range modeQuestion.FindAllStringSubmatch(out, -1) {
				state := 0
				if strings.Contains(" "+modes+" ", " "+m[1]+" ") {
					state = 2
				}
				answer(fmt.Sprintf("\x1b[?%s;%d$y", m[1], state))
			}
			if strings.Contains(out, "\x1b[c") {
				answer("\x1b[?62;c")
			}
		}
	}()
	e.settle()
	if !strings.Contains(strings.Join(args, " "), "khmer-font.lua") {
		// Without the plugin, a slow Neovim draws before it counts by letter groups.
		e.ask(`execute("mode")`)
		e.settle()
	}
	return e
}

// terminal names the terminal. Neovim asks Apple's Terminal no questions about modes.
func terminal(modes string) string {
	if modes == "apple" {
		return "Apple_Terminal"
	}
	return ""
}

func (e *editor) ask(expr string) string {
	e.t.Helper()
	for try := 0; ; try++ {
		wait, cancel := context.WithTimeout(context.Background(), 2*time.Second) // a question on the screen blocks
		out, err := exec.CommandContext(wait, "nvim", "--clean", "--headless", "--server", e.socket, "--remote-expr", expr).Output()
		cancel()
		if err == nil {
			return string(out)
		}
		if try == 10 {
			e.t.Fatalf("Neovim does not answer %q: %v\n%s", expr, err, e.s.Text())
		}
		e.tty.Write([]byte("\r"))
		time.Sleep(50 * time.Millisecond)
	}
}

// settle waits until Neovim has drawn everything.
func (e *editor) settle() {
	e.t.Helper()
	e.ask("1")
	for start := time.Now(); time.Since(start) < 5*time.Second; time.Sleep(10 * time.Millisecond) {
		e.mu.Lock()
		quiet := !e.last.IsZero() && time.Since(e.last) > 80*time.Millisecond
		e.mu.Unlock()
		if quiet {
			return
		}
	}
}

func (e *editor) keys(text string) {
	e.t.Helper()
	e.mu.Lock()
	e.raw.Reset()
	e.mu.Unlock()
	e.tty.Write([]byte(text))
	time.Sleep(30 * time.Millisecond)
	e.settle()
}

// check compares every cell of Neovim's own screen with the converter's. On a busy computer
// the last output can still be on its way, so a difference counts only when it stays.
func (e *editor) check(step string) {
	e.t.Helper()
	var wrong []string
	for start := time.Now(); time.Since(start) < 3*time.Second; time.Sleep(50 * time.Millisecond) {
		if wrong = e.compare(); len(wrong) == 0 {
			return
		}
	}
	for _, w := range wrong[:min(3, len(wrong))] {
		e.t.Errorf("%s: %s", step, w)
	}
	if len(wrong) > 3 {
		e.t.Errorf("%s: %d rows are wrong", step, len(wrong))
	}
}

func (e *editor) compare() (wrong []string) {
	e.t.Helper()
	const grid = `join(map(range(1, &lines), {_, y -> join(map(range(1, &columns), {_, x -> screenstring(y, x)}), "\x1f")}), "\x1e")`
	rows := strings.Split(strings.TrimRight(e.ask(grid), "\n"), "\x1e")
	floats := strings.TrimSpace(e.ask(`len(filter(nvim_list_wins(), {_, w -> nvim_win_get_config(w).relative != ""}))`)) != "0"
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(rows) != len(e.s.rows) {
		return []string{fmt.Sprintf("Neovim has %d rows, the converter %d", len(rows), len(e.s.rows))}
	}
	for y, line := range rows {
		want := strings.Split(line, "\x1f")
		for x, c := range e.s.rows[y] {
			got := c.text
			if got == "" && c.width == 1 {
				got = " "
			}
			border := func(x int) bool {
				return x >= 0 && x < len(want) && want[x] != "" && strings.Contains("│┌┐└┘─", want[x])
			}
			if floats && got == " " && x < len(want) && (want[x] == "" && border(x-1) || border(x+1)) {
				continue // half of a wide character under a floating window is drawn as a blank
			}
			if x < len(want) && got != want[x] {
				wrong = append(wrong, fmt.Sprintf("row %d column %d is %q, Neovim has %q", y, x, got, want[x]))
				break
			}
		}
	}
	return wrong
}

const khmerLine = "ភាសាខ្មែរជាភាសាផ្លូវការរបស់ប្រទេសកម្ពុជា ស្ត្រី និងកុមារ កំពុងរៀនអក្សរ ៤៣ ក្នុងសាលារៀនភ្នំពេញ កេរ្តិ៍ឈ្មោះល្អ "

func khmerFile(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "  {\n    name: \"line %d\",\n    nameKm: \"សួស្តី ពិភពលោក កម្ពុជា\",\n    text: \"%s\",\n  },\n", i, strings.Repeat(khmerLine, 2))
	}
	name := filepath.Join(t.TempDir(), "page.txt")
	if err := os.WriteFile(name, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

// A file list on the left and long Khmer lines on the right: scrolling must not leave
// pieces of the text in the file list.
func TestNeovimSidebar(t *testing.T) {
	for name, modes := range map[string]string{"kitty": "2026 2031 2048", "margins": "69 2026 2027 2031 2048"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := startEditor(t, 120, 30, modes, "-c", "set nowrap number", "-c", "topleft 30vnew", "-c", "call setline(1, map(range(1,60), '\"file \" . v:val'))", "-c", "wincmd l", khmerFile(t))
			e.check("start")
			for _, keys := range []string{"\x05\x05\x05", "\x04", "\x15", "20j", "zl", "10zl", "0", "\x06", "\x02", "G", "gg"} {
				e.keys(keys)
				e.check(fmt.Sprintf("after %q", keys))
			}
		})
	}
}

// plugin installs the Neovim plugin in a temporary folder and returns the arguments to load it.
func plugin(t *testing.T) []string {
	t.Helper()
	dir := t.TempDir()
	table, file := filepath.Join(dir, "widths.txt"), filepath.Join(dir, "khmer-font.lua")
	for name, data := range map[string][]byte{table: []byte(khmer.Table()), file: nvim.Plugin(table)} {
		if err := os.WriteFile(name, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"--cmd", "let g:khmer_font = v:true", "--cmd", "source " + file}
}

// checkExact checks that the terminal shows every character in the column Neovim gave it.
func (e *editor) checkExact(step string) {
	e.t.Helper()
	e.check(step)
	e.mu.Lock()
	defer e.mu.Unlock()
	for y, row := range e.s.rows {
		if _, at := e.s.layout(row); at[len(row)] != len(row) {
			e.t.Errorf("%s: row %d is %d columns wide: %q", step, y, at[len(row)], show(e.s, y))
		}
		double := slices.ContainsFunc(row, func(c Cell) bool { return c.width == 2 && startsWithKhmer(c.text) })
		for x, c := range e.s.origins[y].cells {
			if double && (row[x].width == 0 || khmer.IsPiece(row[x].text)) {
				continue // part of a word, which may stand a column to the left
			}
			if want := row[x]; !startsWithKhmer(want.text) && !same(Cell{want.text, want.width, Style{}}, Cell{c.text, c.width, Style{}}) {
				e.t.Errorf("%s: row %d column %d shows %q, want %q", step, y, x, c.text, want.text)
				break
			}
		}
	}
}

func TestNeovimPluginKeepsColumns(t *testing.T) {
	for name, set := range map[string]string{"wrap": "set wrap", "linebreak": "set wrap linebreak breakindent", "nowrap": "set nowrap"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := append(plugin(t), "-c", set+" number", "-c", "vsplit", khmerFile(t))
			e := startEditor(t, 101, 30, "2026 2031 2048", args...)
			e.checkExact("start")
			for _, keys := range []string{"\x05\x05\x05", "\x04", "20j", "7zl", "0", "G", "gg", "3jyyp", "dd", "3dd", "u", "Aស្ត្រី កម្ពុជា", "\x1b", "0f\"a៤៣ថ្ងៃ", "\x1b", "uuu", ":vert resize 33\r", "v5jh", "\x1b", "\x16" + "3j5l", "\x1b"} {
				e.keys(keys)
				e.checkExact(fmt.Sprintf("after %q", keys))
			}
		})
	}
}

// Neovim 0.13 counts two columns for groups such as ខ្មែ and វា. setcellwidths makes older
// versions do the same for these letters, so the test means the same in all of them.
func TestNeovimTwoColumnGroups(t *testing.T) {
	const line = "ខ្មែន លោង វាខ្មែន វាន់ វា| កាស្ត្រី ក្រោង \\\"វា\\\", លោវាលោ end "
	for name, set := range map[string]string{"wrap": "wrap", "linebreak": "wrap linebreak", "nowrap": "nowrap"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := append(plugin(t), "-c", "call setcellwidths([[0x1780,0x1781,2],[0x179B,0x179C,2]])", "-c", "set number "+set,
				"-c", `call setline(1, map(range(40), 'v:val . " `+line+line+`"'))`, "-c", "vsplit")
			e := startEditor(t, 101, 24, "2026", args...)
			if got := strings.TrimSpace(e.ask(`strwidth("ខ្មែ") . strwidth("ស្ត្រី")`)); got != "21" {
				t.Fatalf("widths are %s, want 21", got)
			}
			e.checkExact("start")
			for _, keys := range []string{"\x05\x05", "\x04", "\x15", "7zl", "0", "Aខ្មែវា", "\x1b", "0wiលោ", "\x1b", "x", "u", "dd", ":vert resize 37\r", "v5jh", "\x1b", "G", "gg"} {
				e.keys(keys)
				e.checkExact(fmt.Sprintf("after %q", keys))
			}
		})
	}
}

// Neovim does not ask Apple's Terminal about letter groups, so the plugin turns them on.
func TestNeovimInAppleTerminal(t *testing.T) {
	e := startEditor(t, 120, 30, "apple", append(plugin(t), "-c", "set nowrap number", "-c", "topleft 30vnew", "-c", "wincmd l", khmerFile(t))...)
	e.checkExact("start")
	for _, keys := range []string{"\x05\x05\x05", "\x04", "10zl", "0", "G", "gg"} {
		e.keys(keys)
		e.checkExact(fmt.Sprintf("after %q", keys))
	}
}

// While a stack is typed in the command line, Neovim first sends its letters as cells of
// their own, which looks the same as one group. The plugin asks for a clean picture.
func TestNeovimCommandLine(t *testing.T) {
	e := startEditor(t, 80, 20, "2026", append(plugin(t), khmerFile(t))...)
	for _, keys := range []string{":", "echo 'ក", "ស", "្", "ត", "្", "រ", "ី", "ខ្មែរ", "\x7f\x7f", " x'", "\x02\x02\x02", "ង", "\r"} {
		e.keys(keys)
		e.check(fmt.Sprintf("after %q", keys))
	}
	e.keys("/ស្ត្រី")
	e.keys("\r")
	e.check("after a search")
}

// randomRuns can be raised with KHMER_FONT_RUNS to search for rare problems.
func randomRuns() int {
	if n, err := strconv.Atoi(os.Getenv("KHMER_FONT_RUNS")); err == nil {
		return n
	}
	return 4
}

// Random edits, windows and sizes: Neovim and the converter must always agree.
func TestNeovimRandom(t *testing.T) {
	for seed := range int64(randomRuns()) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			random := rand.New(rand.NewSource(seed))
			pick := func(list ...string) string { return list[random.Intn(len(list))] }
			text := func() string {
				var b strings.Builder
				for range 1 + random.Intn(12) {
					b.WriteString(pick("ស្ត្រី", "ការងារ", "ស្រ្តី", "កេរ្តិ៍", "៤៣", "។", " ", " ", "abc", "漢字", "é", "👍🏽", "❤️", "🇰🇭", "👨‍👩‍👧", "क्षि", "្", "ា", "ក្", "ក\u200bខ", "│"))
				}
				return b.String()
			}
			var args []string
			with := seed%2 == 0
			if with {
				args = plugin(t)
			}
			file := khmerFile(t)
			e := startEditor(t, 90, 24, "2026 2031 2048", append(args, "-c", "set wrap number", file)...)
			for step := range 45 {
				var keys string
				switch random.Intn(14) {
				case 0, 1:
					keys = pick("i", "a", "A", "I", "o", "O") + text() + "\x1b"
				case 2:
					keys = pick("\x04", "\x15", "\x05", "\x19", "\x06", "\x02", "G", "gg", "zt", "zz")
				case 3:
					keys = pick("dd", "3dd", "x", "D", "J", "yyp", "db", "~", ">>")
				case 4:
					keys = pick("u", "\x12", "uu")
				case 5:
					keys = pick("w", "5l", "$", "0", "7j", "4k", "e", "b")
				case 6:
					keys = pick("\x17v", "\x17s", "\x17c", "\x17w")
				case 7:
					keys = pick(":set wrap!\r", ":set linebreak!\r", ":set number!\r", ":set cursorline!\r")
				case 8:
					keys = pick("20zl", "10zh", "zs")
				case 9:
					keys = pick("viwy", "Vjy", "v5jd", "\x162j3ly", "vjc"+text()) + "\x1b"
				case 10:
					keys = ":call nvim_open_win(nvim_create_buf(0,1),0,{'relative':'cursor','row':1,'col':3,'width':20,'height':4,'border':'single'})\r"
				case 11:
					keys = ":fclose!\r"
				case 12:
					keys = `:exe "s/\u1780/\u179f\u17d2\u178f/ge"` + "\r"
					if with {
						e.keys(":s/ក/ស្ត្រី/ge")
						keys = "\r"
					}
				case 13:
					cols, rows := 40+random.Intn(70), 12+random.Intn(20)
					e.mu.Lock()
					e.s.Resize(cols, rows)
					e.mu.Unlock()
					pty.Setsize(e.tty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
				}
				e.keys(keys)
				name := fmt.Sprintf("step %d, after %q", step, keys)
				e.check(name)
				if e.ask("mode()") != "n" {
					e.keys("\x1b\x1b\r")
				}
				if t.Failed() {
					t.Logf("Neovim sent %q", e.raw.String())
					return
				}
			}
		})
	}
}

// The plugin must find the same pieces as the converter.
func TestNeovimPluginPieces(t *testing.T) {
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("Neovim is not installed")
	}
	letters := []rune("កខគងចញដតនបមយរលសហអ")
	marks := []rune("ាិីឹុូួើេែោៅំះ់៉៊៍័")
	random := rand.New(rand.NewSource(1))
	var groups, want []string
	for range 4000 {
		g := []rune{letters[random.Intn(len(letters))]}
		for range random.Intn(4) {
			if random.Intn(2) == 0 {
				g = append(g, 0x17D2, letters[random.Intn(len(letters))])
			} else {
				g = append(g, marks[random.Intn(len(marks))])
			}
		}
		groups, want = append(groups, string(g)), append(want, string(khmer.Pieces(g)))
	}
	dir := t.TempDir()
	input, script := filepath.Join(dir, "groups"), filepath.Join(dir, "script.lua")
	const perLine = 10
	var text strings.Builder
	for i, g := range groups {
		text.WriteString(g + " ")
		if i%perLine == perLine-1 {
			text.WriteString("\n")
		}
	}
	os.WriteFile(input, []byte(text.String()), 0o644)
	os.WriteFile(script, fmt.Appendf(nil, `
vim.api.nvim_list_uis = function() return { { stdout_tty = true } } end
vim.cmd.edit(%q)
for i = 1, vim.api.nvim_buf_line_count(0), 20 do
  vim.api.nvim_win_set_cursor(0, { i, 0 })
  vim.cmd.redraw()
end
local ns, out = vim.api.nvim_get_namespaces()["khmer-font"], {}
for i = 1, vim.api.nvim_buf_line_count(0) do
  local at = {}
  for _, m in ipairs(vim.api.nvim_buf_get_extmarks(0, ns, { i - 1, 0 }, { i - 1, -1 }, { details = true })) do
    at[m[3]] = m[4].virt_text[1][1]
  end
  local pos = 0
  for g in vim.fn.getline(i):gmatch("(%%S+) ") do
    out[#out + 1] = vim.api.nvim_strwidth(g) .. "\t" .. (at[pos + #g] or "")
    pos = pos + #g + 1
  end
end
vim.fn.writefile(out, %q)
`, input, input+".out"), 0o644)
	if out, err := exec.Command("nvim", append(append([]string{"--headless", "--clean", "-n"}, plugin(t)...), "-l", script)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	data, err := os.ReadFile(input + ".out")
	if err != nil {
		t.Fatal(err)
	}
	wrong := 0
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != len(want) {
		t.Fatalf("%d results for %d groups", len(lines), len(want))
	}
	for i, line := range lines {
		width, got, _ := strings.Cut(line, "\t") // Neovim itself gives this many columns
		own, _ := strconv.Atoi(width)
		all := []rune(want[i])
		if missing := string(all[min(own, len(all)):]); own < 1 || got != missing {
			if wrong++; wrong < 6 {
				t.Errorf("%q: the plugin adds %q, want %q", groups[i], got, missing)
			}
		}
	}
	t.Logf("%d groups, %d wrong", len(groups), wrong)
}

// The plugin must stay off in a window that still runs an older khmer-font.
func TestNeovimPluginNeedsThisVersion(t *testing.T) {
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("Neovim is not installed")
	}
	load := plugin(t)[2:] // without g:khmer_font
	for env, want := range map[string]string{"KHMER_FONT_NVIM=": "0", "KHMER_FONT_NVIM=41": "0", "KHMER_FONT_NVIM=42": "1"} {
		cmd := exec.Command("nvim", append([]string{"--headless", "--clean", "-n"}, append(load, "-c", "call writefile([get(g:, 'loaded_khmer_font', 0) ? 1 : 0], '/dev/stdout')", "-c", "qa!")...)...)
		cmd.Env = append(os.Environ(), "KHMER_FONT_ACTIVE=/dev/ttys001", "KHMER_FONT_PID=42", env)
		out, err := cmd.Output()
		if err != nil || strings.TrimSpace(string(out)) != want {
			t.Errorf("%s: loaded %q, want %s (%v)", env, out, want, err)
		}
	}
}
