//go:build !windows && !darwin

package main

const tunnelMTU = 16384

func openPage(url string) error { return unsupportedSystem }
func osDriver() proxyDriver     { return noSystem{} }

type noSystem struct{}

func (noSystem) slots() []string                  { return nil }
func (noSystem) preflight(string) error           { return unsupportedSystem }
func (noSystem) read(string) (proxyOption, error) { return proxyOption{}, unsupportedSystem }
func (noSystem) enable(string, string) error      { return unsupportedSystem }
func (noSystem) disable(string) error             { return unsupportedSystem }
