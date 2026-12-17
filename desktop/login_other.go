//go:build !darwin && !windows

package main

func osLoginFile() (string, error)           { return "", unsupportedSystem }
func loginBytes(_, _ string) ([]byte, error) { return nil, unsupportedSystem }
