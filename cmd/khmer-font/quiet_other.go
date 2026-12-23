//go:build !darwin

package main

func (a *app) closeQuietly() error { return nil }

func (a *app) undoCloseQuietly() error { return nil }
