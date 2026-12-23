//go:build !darwin

package main

type guard struct{}

func startGuard() *guard { return nil }

func (*guard) show(string) {}

func runGuard([]string) {}
