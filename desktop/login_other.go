//go:build !darwin && !windows

package main

var unsupportedLogin = osError{"Start Connect manually on this operating system.", "이 운영체제에서는 Connect를 직접 실행하세요."}

func osLoginFile() (string, error)           { return "", unsupportedLogin }
func loginBytes(_, _ string) ([]byte, error) { return nil, unsupportedLogin }
