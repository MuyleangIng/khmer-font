package main

// Windows Terminal does not ask about programs, only about several tabs.
type front struct{}

func newFront() *front { return &front{} }

func (*front) begin() {}

func (*front) show(bool, func() string) {}

func (c *winChild) program() string { return "" }

func (c *winChild) busy() bool { return false }

func (*front) follow(func() string) {}
