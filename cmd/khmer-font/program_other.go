//go:build !darwin && !windows

package main

func (c unixChild) program() string { return "" } // only macOS Terminal needs it
