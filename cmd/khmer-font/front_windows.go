package main

// Windows Terminal does not ask about programs, only about several tabs.
type front struct{}

func newFront() *front { return &front{} }

func (*front) show(bool) {}

func (c *winChild) busy() bool { return false }
