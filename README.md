# khmer-font

Joined Khmer in terminals that cannot join Khmer letters by themselves.

[![test](https://github.com/MuyleangIng/khmer-font/actions/workflows/test.yml/badge.svg)](https://github.com/MuyleangIng/khmer-font/actions/workflows/test.yml)
[![newest version](https://img.shields.io/github/v/release/MuyleangIng/khmer-font)](https://github.com/MuyleangIng/khmer-font/releases/latest)
[![license: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

![The same Khmer text in the same terminal engine: broken without khmer-font, joined and aligned with it](docs/before-after.png)

## How it works

![Programs keep normal Khmer Unicode, khmer-font joins each letter group, and the terminal draws pieces of one column](docs/how-it-works.png)

`khmer-font` runs your normal shell inside it. It is a converter: it swaps each Khmer
letter group for ready-made pieces, one terminal column wide, from a special font named
"Khmer Cells". It makes that font itself from any Khmer font you choose. Your files and
commands keep normal Khmer Unicode.

## Install

macOS and Linux:

```bash
curl -fsSL https://github.com/MuyleangIng/khmer-font/releases/latest/download/install.sh | sh
```

Windows, in PowerShell:

```powershell
irm https://github.com/MuyleangIng/khmer-font/releases/latest/download/install.ps1 | iex
```

Choose a font with the arrow keys, then restart your terminal. On a Mac, khmer-font can
restart it for you.
No administrator rights are needed. The download is checked before it runs.

## Use

| Command | What it does |
| --- | --- |
| `khmer-font` | open the menu |
| `khmer-font font [name]` | choose a font, with previews |
| `khmer-font list` | all fonts by name |
| `khmer-font search [text]` | search all Khmer fonts on Google Fonts |
| `khmer-font add FILE [BOLD]` | use your own TTF or OTF font |
| `khmer-font size [size]` | `small`, `normal` or `large` Khmer letters |
| `khmer-font preview [text]` | see the current font |
| `khmer-font on`, `off` | join Khmer in every new window, or not |
| `khmer-font run [command]` | join Khmer in this window only |
| `khmer-font copy` | repair Khmer text you copied with the mouse |
| `khmer-font copy --auto on` | select text in a terminal to copy it, with Khmer repaired (GNOME, Mac) |
| `khmer-font decode` | repair text from a pipe or file: `khmer-font decode < copied.txt` |
| `khmer-font status` | show your choices |
| `khmer-font report` | what to send us when something is wrong; it sends nothing itself |
| `khmer-font update` | get the newest version |
| `khmer-font uninstall` | remove everything |
| `khmer-font licenses` | the licenses of the fonts inside |

30 Khmer fonts are inside the program, so choosing one is instant and needs no internet.
Popular ones such as Kantumruy Pro, Siemreap, Noto Sans Khmer and Khmer OS System come
first. Type to search:

![The font menu with a preview of each Khmer font](docs/fonts.png)

### Update

`khmer-font update` shows each step: it looks for a new version, downloads it with a progress
bar, checks that the download is complete, installs it, and prepares your font again. Your
font, size and settings stay. At the end restart the terminal; on a Mac, khmer-font offers to
do that for you. It never goes back to an older version.

### Restart after changing the font or size, or after an update

The last message shows the steps for the terminal you use:

![The message after choosing a font, with the steps to restart Terminal](docs/restart.png)

| Terminal | How |
| --- | --- |
| Every Mac terminal and editor | press Cmd+Q, then open it again |
| Windows Terminal | close all of its windows, then open it again |
| VS Code and similar editors | quit the whole editor, then open it again |
| Linux terminals | close all windows of the terminal, then open it again |
| tmux | `tmux kill-server`, then restart the terminal too |
| SSH | install khmer-font on the computer you sit at, and restart its terminal |

If you see boxes instead of letters, add the font `Khmer Cells` after your own font in the
terminal's settings. For kitty: `symbol_map U+100000-U+10FFFD Khmer Cells`. On a Mac, kitty
needs this line also when a letter shows an Apple symbol: Apple's fonts use the same codes.

### Neovim

Setup adds a small plugin when it finds Neovim (0.11 or newer). It tells Neovim how many
columns each joined letter group takes, so wrapped lines, splits, floating windows, the
cursor and the mouse fit the text. It only adds virtual text; your files do not change. It
sleeps outside khmer-font and in graphical Neovims.

- Neovim 0.13 counts two columns for some groups that are drawn in one, such as `វា`. The
  spare column stands behind the word.
- Turn it off with `vim.g.khmer_font = false` in your `init.lua`.
- Installed Neovim after khmer-font? Type `khmer-font setup`.
- Neovim over SSH: copy `site/plugin/khmer-font.lua` and `widths.txt` to that computer,
  correct the path in the first lines, and set `vim.g.khmer_font = true`.

### Closing a window

A terminal asks before it closes a window in which a program runs. khmer-font alone does not
cause that question. It still comes when something else is running, so no work is lost.

| Terminal | How |
| --- | --- |
| macOS Terminal | setup adds khmer-font to the programs it may close without asking. A small helper shows Terminal the name of the program that really runs, for the question and the title |
| GNOME Terminal, Xfce Terminal, Konsole | khmer-font steps behind your shell while you are at the prompt |
| kitty, Ghostty | khmer-font tells them when your shell waits at the prompt |
| WezTerm | add `'khmer-font'` to `skip_close_confirmation_for_processes_named` in its config |
| iTerm2, Alacritty, Windows Terminal | they do not ask about programs by default |

### What it changes

| System | Changes |
| --- | --- |
| macOS, Linux | your user font folder, a marked block in `.zshrc`, `.bash_profile`, `.bashrc` or `config.fish`, files in `~/.local/share/khmer-font` |
| Windows | your user fonts, your user PATH, a Windows Terminal add-on, files in `%LOCALAPPDATA%\khmer-font` |
| macOS Terminal | khmer-font and your shell are added to the programs it may close without asking; it still asks when something else runs |
| VS Code | the font is added to `terminal.integrated.fontFamily` |
| Neovim | `site/plugin/khmer-font.lua` in its data folder, usually `~/.local/share/nvim` |
| Automatic copy, only after `copy --auto on` | Mac: a launch agent in `~/Library/LaunchAgents`. GNOME: an extension in `~/.local/share/gnome-shell/extensions`, and its name in the list of extensions that are on (taken off the list of those switched off) |

The first version of every changed settings file is kept as `<file>.before-khmer-font`.
`khmer-font uninstall` undoes all of it.

### Copy real Khmer without an extra step

```sh
khmer-font copy --auto on    # off, status
```

Setup asks whether to turn it on. `khmer-font status` shows whether it works, and what to do
when it does not.

| Where | What happens |
| --- | --- |
| GNOME (tried with Ptyxis and kitty on GNOME 51) | select text in a terminal and it is copied, as normal Khmer, and "Copied" appears for a moment. Log out and in once after turning it on |
| Mac, iTerm2, kitty or Ghostty with their copy-on-select setting | select text and paste normal Khmer |
| Mac, macOS Terminal | select, press Cmd+C, and paste normal Khmer |

On GNOME a small extension does this. Each selection in a terminal replaces what you copied
before, English too. In other apps selecting works as before.

On a Mac a small background program looks at the clipboard twice a second and writes to it
only when a terminal, or an editor with a terminal inside, put khmer-font's pieces there.
macOS may ask you to allow it to read the clipboard.

`khmer-font uninstall` removes both. The Mac program is tested on GitHub's Mac machines, but
nobody has tried it in a terminal on a Mac yet. The GNOME extension was tried with Ptyxis and
kitty in a separate GNOME 51 session without a screen, with simulated mouse drags. Tell us
how it works for you.

### Copy real Khmer in kitty

[`extras/kitty/khmer_copy.py`](extras/kitty/khmer_copy.py) copies the selected text as normal
Khmer, so you can paste it anywhere without `khmer-font copy`. Put the file in
`~/.config/kitty/` and add this to `kitty.conf`:

```
map ctrl+shift+c kitten khmer_copy.py
```

With `copy_on_select` on, selecting alone still copies the pieces. Press the shortcut after you
select.

## Checked

| Where | Result |
| --- | --- |
| Apple Terminal, macOS 26 | works |
| VS Code's terminal engine (xterm.js 6) | works; the VS Code app itself is not checked |
| GNOME Terminal, Konsole, Xfce Terminal, kitty, Alacritty (Debian) | work without extra settings |
| xterm and the Linux text console | cannot use a second font; khmer-font stays off there |
| Shells: zsh, bash, fish | work |
| Neovim 0.12 in kitty, macOS | works |
| Neovim 0.12 and 0.13 | automatic tests compare every cell with the screen of a real Neovim |
| Windows 11 and Server, PowerShell 5 and 7 | install, joining and typing pass automatic tests; nobody looked at it on a real screen yet |
| iTerm2, Ghostty, WezTerm, Warp | not checked |

![Khmer in GNOME Terminal, Konsole, Xfce Terminal, kitty and Alacritty on Linux](docs/linux.png)

Something looks wrong? Type `khmer-font report` and
[tell us](https://github.com/MuyleangIng/khmer-font/issues). A screenshot helps most.

## Known limits

- Khmer copied with the mouse holds private characters. Run `khmer-font copy`, then paste,
  or turn on `khmer-font copy --auto on` once (GNOME, Mac).
  Pasting into the same terminal works without it.
- A full line of Khmer in `vim` (not Neovim) can be wider than the window; the line slides when the
  cursor reaches the hidden part.
- macOS `vim` sometimes leaves a wrong letter after redrawing. It does this without
  khmer-font too. Ctrl+L repairs it.
- For SSH from a Mac to Linux, use `KHMER_FONT_WIDTHS=linux khmer-font run ssh host`.

## Khmer without khmer-font

Terminals should show Khmer correctly by themselves. We measured what goes wrong in Windows
Terminal and PowerShell, and why: [Khmer in Windows Terminal and PowerShell](docs/khmer-on-windows.md).
It is reported to [Windows Terminal](https://github.com/microsoft/terminal/issues/21115) and
[PowerShell](https://github.com/PowerShell/PSReadLine/issues/5215). A thumbs up on the first
post there helps; please do not write "+1".

## Build

```bash
go build -o bin/khmer-font ./cmd/khmer-font
```

```bash
go test ./...
```

`go run ./tools/bundle KHMEROS_FOLDER` collects the newest fonts and makes the menu previews.
`internal/khmer/pieces.txt` numbers the pieces: the program and installed fonts must use
the same file.

### Release

Push the commit, then a tag. GitHub publishes the files when that commit has passed all
tests on macOS, Linux and Windows.

```bash
git tag v1.2.3
```

```bash
git push origin v1.2.3
```

## Contributors

Made by [Ing Muyleang](https://github.com/MuyleangIng), with thanks to everyone who helps:

- [hu13](https://github.com/hu13): much faster output of long Khmer text
- [linhcheu](https://github.com/linhcheu): folders of new tabs on Linux, copying real Khmer in kitty and,
  without an extra step, on GNOME and Mac
- [SongUylong](https://github.com/SongUylong): Khmer in Neovim

## License

The code is under the [MIT license](LICENSE).

Fonts are not part of that license and keep their own. The program holds fonts from Google
Fonts (SIL Open Font License) and Khmer OS fonts by Danh Hong and Open Forum of Cambodia
(LGPL 2.1 or later). `khmer-font licenses` shows every text. Check the license before you
share a converted font.
The letter groups come from the Khmer word list of Unicode ICU
(`internal/khmer/LICENSE-ICU`).

The idea of printing ready-joined Khmer as one-column pieces was first used in
[Rayu](https://github.com/Choeng-Rayu/rayucode-v2/pull/79). This project has its own code.
