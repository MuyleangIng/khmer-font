//go:build !darwin

package main

import "errors"

// Other systems have no safe way to close a terminal and open it again.
func canReopen() bool { return false }

func reopen() error { return errors.New("not possible here") }
