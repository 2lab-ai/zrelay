//go:build !darwin

package main

import "os"

func wifiEntry([]string) (bool, error) { return true, os.ErrInvalid }
