package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"khmer-font/internal/khmer"
	"khmer-font/internal/nvim"
)

// neovimPlugin is a place where Neovim loads plugins by itself, also with lazy.nvim.
func neovimPlugin(home string) string {
	dir, name := os.Getenv("XDG_DATA_HOME"), "nvim"
	if runtime.GOOS == "windows" {
		name = "nvim-data"
		if dir == "" {
			dir = os.Getenv("LOCALAPPDATA")
		}
		if dir == "" {
			dir = filepath.Join(home, "AppData", "Local")
		}
	} else if dir == "" {
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, name, "site", "plugin", "khmer-font.lua")
}

// addNeovim tells Neovim how wide joined Khmer is, when this computer has Neovim.
func (a *app) addNeovim() error {
	if _, err := exec.LookPath("nvim"); err != nil {
		if _, err := os.Stat(filepath.Join(a.home, ".config", "nvim")); err != nil {
			return nil
		}
	}
	table := a.path("widths.txt")
	return writeAll(map[string][]byte{table: []byte(khmer.Table()), neovimPlugin(a.home): nvim.Plugin(table)})
}

func (a *app) removeNeovim() error {
	err := os.Remove(neovimPlugin(a.home))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
