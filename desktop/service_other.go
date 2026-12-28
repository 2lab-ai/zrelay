//go:build !darwin

package main

import "os"

func serviceEntry([]string) error { return os.ErrInvalid }

func serviceReady() bool { return false }
