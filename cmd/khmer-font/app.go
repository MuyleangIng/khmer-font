package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"khmer-font/internal/bundle"
	"khmer-font/internal/cells"
	"khmer-font/internal/google"
)

// config is what the user chose.
type config struct {
	Font string `json:"font"`
	Size string `json:"size"`
	Own  bool   `json:"own,omitempty"` // Font is the user's own file
	On   bool   `json:"on"`            // start in every new window

	// What we added to the settings of macOS Terminal, to undo it.
	QuietShell    string   `json:"quietShell,omitempty"`
	QuietProfiles []string `json:"quietProfiles,omitempty"`
}

const readyText = "khmer-font is ready"

const defaultFont = "Kantumruy Pro"

type app struct {
	home, dir string
	config
}

func open() (*app, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	a := &app{home: home, dir: dataDir(home)}
	a.config = config{Font: defaultFont, Size: "normal"}
	if data, err := os.ReadFile(a.path("config.json")); err == nil {
		if err := json.Unmarshal(data, &a.config); err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", a.path("config.json"), err)
		}
	}
	if cells.Sizes[a.Size] == 0 {
		a.Size = "normal"
	}
	return a, nil
}

func (a *app) path(parts ...string) string {
	return filepath.Join(append([]string{a.dir}, parts...)...)
}

func (a *app) program() string { return a.path("bin", programName) }

func (a *app) installed() bool {
	_, err := os.Stat(a.path("config.json"))
	return err == nil
}

func (a *app) save() error {
	data, _ := json.MarshalIndent(a.config, "", "  ")
	return replaceFile(a.path("config.json"), append(data, '\n'), 0o644)
}

func slug(name string) string {
	return strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 0x7F {
			return r
		}
		return '-'
	}, strings.ToLower(name)), "-")
}

// files returns where the original files of a font are kept.
func (a *app) files(name string, own bool) (regular, bold string) {
	kind := "google"
	if own {
		kind = "own"
	}
	base := a.path("fonts", kind, slug(name))
	return base + "-Regular.font", base + "-Bold.font"
}

// original returns the files of a font: from the bundle, the user's own, or Google Fonts.
func (a *app) original(c config) (regular, bold []byte, err error) {
	if !c.Own {
		if regular, bold = bundle.Get(c.Font); regular != nil {
			return regular, bold, nil
		}
	}
	r, b := a.files(c.Font, c.Own)
	if _, err := os.Stat(r); err != nil {
		if c.Own {
			return nil, nil, fmt.Errorf("the file of %s is missing, add it again", c.Font)
		}
		err := working("Downloading "+c.Font+" from Google Fonts", func() (err error) {
			if regular, bold, err = google.Download(c.Font); err != nil {
				return err
			}
			return writeAll(map[string][]byte{r: regular, b: bold})
		})
		return regular, bold, err
	}
	if regular, err = os.ReadFile(r); err != nil {
		return nil, nil, err
	}
	bold, err = os.ReadFile(b)
	return regular, bold, err
}

// build makes the terminal font from the chosen design and installs it.
func (a *app) build(c config) error {
	regular, bold, err := a.original(c)
	if err != nil {
		return err
	}
	err = working(fmt.Sprintf("Preparing %s for your terminal", c.Font), func() error {
		out := map[string][]byte{}
		for style, data := range map[string][]byte{"Regular": regular, "Bold": bold} {
			weight := 400
			if style == "Bold" {
				weight = 700
			}
			src, err := cells.Open(data, weight)
			if err != nil {
				return fmt.Errorf("%s: %w", c.Font, err)
			}
			src.Name = c.Font
			out[style] = cells.Build(src, style == "Bold", cells.Sizes[c.Size], version)
		}
		return installFonts(a.home, out)
	})
	if err != nil {
		return err
	}
	a.config = c
	return a.save()
}

func writeAll(files map[string][]byte) error {
	for path, data := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := replaceFile(path, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) use(c config) error {
	if err := a.build(c); err != nil {
		return err
	}
	showRestart(fmt.Sprintf("%s is installed, size %s", c.Font, c.Size), "")
	return nil
}

// own lists the fonts the user added.
func (a *app) own() (names []string) {
	list, _ := filepath.Glob(a.path("fonts", "own", "*.name"))
	for _, f := range list {
		if data, err := os.ReadFile(f); err == nil {
			names = append(names, strings.TrimSpace(string(data)))
		}
	}
	return
}

// known lists the fonts in the menu: the popular ones first, then the rest by name.
func known() (names []string) {
	for _, f := range bundle.List() {
		names = append(names, f.Name)
	}
	for _, n := range cells.Names() { // fonts with a preview that are downloaded when chosen
		if !strings.HasPrefix(n, "size:") && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return
}

func find(names []string, name string) string {
	for _, n := range names {
		if strings.EqualFold(n, name) || slug(n) == slug(name) {
			return n
		}
	}
	return ""
}

// pickFont shows the font menu.
func (a *app) pickFont(title string, google []string) (config, error) {
	var items []item
	var list []config
	start := 0
	popular := map[string]bool{}
	for _, f := range bundle.List() {
		popular[f.Name] = f.Popular
	}
	add := func(name string, own bool) {
		label := name
		if popular[name] && !own {
			label = "★ " + name
		}
		if own {
			label += " (your font)"
		}
		if name == a.Font && own == a.Own {
			start = len(items)
		}
		items = append(items, item{label, cells.Preview(name)})
		c := a.config
		c.Font, c.Own = name, own
		list = append(list, c)
	}
	for _, n := range a.own() {
		add(n, true)
	}
	for _, n := range google {
		add(n, false)
	}
	i, err := menu(title, items, start)
	if err != nil {
		return a.config, err
	}
	return list[i], nil
}

func (a *app) font(name string) error {
	if name == "" {
		c, err := a.pickFont("Choose a Khmer font", known())
		if err != nil {
			return err
		}
		return a.use(c)
	}
	c := a.config
	if n := find(a.own(), name); n != "" {
		c.Font, c.Own = n, true
		return a.use(c)
	}
	n := find(known(), name)
	if n == "" {
		names, err := google.List()
		if err != nil {
			return err
		}
		if n = find(names, name); n == "" {
			return fmt.Errorf("no Khmer font named %q. See all of them with: khmer-font search", name)
		}
	}
	c.Font, c.Own = n, false
	return a.use(c)
}

// search asks Google Fonts for the newest list.
func (a *app) search(text string) error {
	names, err := google.List()
	if err != nil {
		return err
	}
	var found []string
	for _, n := range names {
		if strings.Contains(strings.ToLower(n), strings.ToLower(text)) {
			found = append(found, n)
		}
	}
	if len(found) == 0 {
		return fmt.Errorf("Google Fonts has no Khmer font with %q in its name", text)
	}
	title := fmt.Sprintf("%d Khmer fonts on Google Fonts", len(found))
	c, err := a.pickFont(title, found)
	if err != nil {
		return err
	}
	return a.use(c)
}

// add takes the user's own font file, and optionally a bold one.
func (a *app) add(args []string) error {
	if len(args) == 0 || len(args) > 2 {
		return errors.New("give the font file: khmer-font add MyFont.ttf [MyFont-Bold.ttf]")
	}
	var data [2][]byte
	for i, file := range args {
		d, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if _, err := cells.Open(d, 400); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		data[i] = d
	}
	if data[1] == nil {
		data[1] = data[0]
	}
	src, _ := cells.Open(data[0], 400)
	name := src.Name
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0]))
	}
	c := a.config
	c.Font, c.Own = name, true
	regular, bold := a.files(name, true)
	if err := writeAll(map[string][]byte{regular: data[0], bold: data[1], a.path("fonts", "own", slug(name)+".name"): []byte(name + "\n")}); err != nil {
		return err
	}
	return a.use(c)
}

var sizeNames = []string{"small", "normal", "large"}

func (a *app) size(name string) error {
	c := a.config
	if name == "" {
		items := make([]item, len(sizeNames))
		for i, n := range sizeNames {
			items[i] = item{n, cells.Preview("size:" + n)}
		}
		i, err := menu("Size of the Khmer letters next to English text", items, slices.Index(sizeNames, a.Size))
		if err != nil {
			return err
		}
		name = sizeNames[i]
	}
	if cells.Sizes[name] == 0 {
		return errors.New("choose a size: small, normal or large")
	}
	c.Size = name
	return a.use(c)
}

func (a *app) preview(text string) {
	fmt.Printf("%s, size %s\n\n", a.Font, a.Size)
	if text != "" {
		fmt.Println(joined(text))
		return
	}
	for _, line := range []string{
		"ព្រះរាជាណាចក្រកម្ពុជា  ជាតិ សាសនា ព្រះមហាក្សត្រ",
		"សួស្តីអ្នកទាំងអស់គ្នា! ខ្ញុំស្រឡាញ់ភាសាខ្មែរ",
		"ស្ត្រី ខ្ញុំ ភ្នំពេញ ជ្រៅ ថ្ងៃ កញ្ញា ក្រុង ឧបករណ៍ ព័ត៌មាន",
		"០១២៣៤៥៦៧៨៩ ៛ ។ ៕ ៖ ៗ   abc ABC 0123456789",
	} {
		line = joined(line)
		fmt.Printf("  %s\n  \x1b[1m%s\x1b[0m\n", line, line)
	}
}

// installProgram copies this program to its own folder, so the downloaded file can go.
func (a *app) installProgram() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	if target, err := filepath.EvalSymlinks(a.program()); err == nil && target == self {
		return nil
	}
	in, err := os.Open(self)
	if err != nil {
		return err
	}
	defer in.Close()
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.program()), 0o755); err != nil {
		return err
	}
	return replaceProgram(a.program(), data)
}

// setup installs everything. With ask unset it keeps earlier choices. ready is the message
// at the end.
func (a *app) setup(ask bool, ready string) error {
	first := !a.installed()
	if first {
		a.On = startsAlready(a.home)
	}
	if err := working("Installing khmer-font "+version, a.installProgram); err != nil {
		return err
	}
	if err := a.build(a.config); err != nil {
		return err
	}
	settings := vscodeSettings(a.home)
	if _, err := os.Stat(filepath.Dir(settings)); err == nil {
		if _, err := editFile(settings, addVSCodeFont); err != nil {
			fmt.Printf("! VS Code not changed: %v\n  Add '%s' to terminal.integrated.fontFamily yourself.\n", err, family)
		}
	}
	if err := a.refreshAutoCopy(); err != nil {
		fmt.Printf("! Automatic copy not updated: %v\n", err)
	}
	if err := a.addNeovim(); err != nil {
		fmt.Printf("! Neovim plugin not installed: %v\n", err)
	}
	if ask {
		c, err := a.pickFont("Choose a Khmer font", known())
		if err == nil && (c.Font != a.Font || c.Own != a.Own) {
			err = a.build(c)
		}
		if err != nil && err != errStopped {
			return err
		}
		start := 0
		if !first && !a.On { // keep "No" selected for people who said no
			start = 1
		}
		i, err := choose("Join Khmer in every new terminal window?", start, "Yes", "No, I will type: khmer-font run")
		stopped := err == errStopped
		if a.On, err = joinChoice(i, err, a.On); err != nil {
			return err
		}
		if stopped && !a.On {
			fmt.Println("! Khmer is not joined in new windows. Turn it on with: khmer-font on")
		}
	}
	if err := a.autostart(a.On); err != nil {
		return err
	}
	if ask {
		a.offerAutoCopy()
	}
	news := ""
	if ready != readyText {
		news = "https://github.com/MuyleangIng/khmer-font/releases/tag/v" + version
	}
	showRestart(fmt.Sprintf("%s: %s, size %s", ready, a.Font, a.Size), news)
	return nil
}

// joinChoice reads the answer to "join Khmer in every new window?". Esc keeps what was:
// stopping here would leave khmer-font half installed, without its command in the shell.
func joinChoice(picked int, err error, now bool) (bool, error) {
	switch {
	case err == errStopped:
		return now, nil
	case err != nil:
		return now, err
	}
	return picked == 0, nil
}

func (a *app) autostart(on bool) error {
	on, err := setStartup(a.home, a.program(), on)
	if err != nil { // the font is fine, so tell the user what is left instead of failing
		fmt.Printf("%s Your terminal settings could not be changed: %v\n  Join Khmer in one window with: %s run\n", paint("1;33", "!"), err, a.program())
		on = false
	}
	a.On = on
	if on {
		if err := a.closeQuietly(); err != nil {
			fmt.Println("! Terminal will still ask before it closes a window with khmer-font.")
		}
	}
	return a.save()
}

func (a *app) uninstall(ask bool) error {
	if ask {
		i, err := choose("Remove khmer-font, its fonts and its settings?", 0, "No, keep it", "Yes, remove everything")
		if err != nil || i == 0 {
			return err
		}
	}
	if err := removeFonts(a.home); err != nil {
		return err
	}
	if _, err := editFile(vscodeSettings(a.home), removeVSCodeFont); err != nil {
		fmt.Println("! VS Code not changed:", err)
	}
	if err := a.autoCopyOff(); err != nil {
		fmt.Println("! Automatic copy not removed:", err)
	}
	if err := a.removeNeovim(); err != nil {
		fmt.Println("! Neovim plugin not removed:", err)
	}
	if err := clearStartup(a.home, a.program()); err != nil {
		return err
	}
	if err := a.undoCloseQuietly(); err != nil {
		fmt.Println("! \"khmer-font\" stays in Terminal > Settings > Profiles > Shell. You can remove it there.")
	}
	if err := removeProgram(a.program()); err != nil {
		return err
	}
	if err := os.RemoveAll(a.dir); err != nil {
		return err
	}
	showRemoved()
	return nil
}

// home is the menu shown when no command is given.
func (a *app) homeMenu() error {
	if !a.installed() {
		return a.setup(true, readyText)
	}
	auto := "Turn on in every new window"
	if a.On {
		auto = "Turn off in new windows"
	}
	i, err := choose(fmt.Sprintf("khmer-font %s   %s, size %s", version, a.Font, a.Size), 0,
		"Change font", "Change letter size", "Preview", auto, "Update", "Uninstall")
	if err != nil {
		return err
	}
	switch i {
	case 0:
		return a.font("")
	case 1:
		return a.size("")
	case 2:
		a.preview("")
	case 3:
		return a.toggle(!a.On)
	case 4:
		return a.update()
	case 5:
		return a.uninstall(true)
	}
	return nil
}

func (a *app) toggle(on bool) error {
	if err := a.autostart(on); err != nil {
		return err
	}
	if a.On {
		done("On in every new window")
	} else {
		done("Off. Start it in one window with: khmer-font run")
	}
	return nil
}

func (a *app) list() {
	for _, n := range a.own() {
		fmt.Printf("  %-22s  your font\n", n)
	}
	inside := bundle.List()
	for _, n := range known() {
		i := slices.IndexFunc(inside, func(f bundle.Font) bool { return f.Name == n })
		where := "ready, no internet needed"
		if i < 0 {
			where = "downloaded when you choose it"
		}
		mark := " "
		if i >= 0 && inside[i].Popular {
			mark = "★"
		}
		fmt.Printf("%s %-22s  %s  %s\n", mark, n, cells.Preview(n), where)
	}
	fmt.Println("\nUse one with: khmer-font font Siemreap")
}

func licenses() {
	last := ""
	for _, f := range bundle.List() {
		fmt.Printf("%s (%s)\n", f.Name, f.Source)
		if f.License != last {
			fmt.Printf("\n%s\n%s\n\n", bundle.License(f), strings.Repeat("-", 70))
		}
		last = f.License
	}
}

func (a *app) status() {
	where := "ready to use"
	if r, _ := bundle.Get(a.Font); r == nil {
		where = "Google Fonts"
	}
	if a.Own {
		where = "your own file"
	}
	fmt.Printf("khmer-font %s\nfont:      %s (%s)\nsize:      %s\nautomatic: %t\nin here:   %t\n",
		version, a.Font, where, a.Size, a.On, inside())
	fmt.Println("auto copy:", copyState(autoCopySystem(runtime.GOOS, os.Getenv("XDG_CURRENT_DESKTOP")), a.autoCopyOn(), output))
	if n := a.own(); len(n) > 0 {
		slices.Sort(n)
		fmt.Println("your fonts:", strings.Join(n, ", "))
	}
}
