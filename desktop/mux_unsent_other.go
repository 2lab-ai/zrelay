//go:build !darwin

package main

import "net"

func unsentGate(net.Conn) func(limit int) error { return nil }
