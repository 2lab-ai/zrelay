package main

import (
	"errors"
	"syscall"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
)

// A failure keeps its cause for errors.Is and rollback handling. Only the
// stage, the Win32 error number and the interface index leave the helper.
type windowsRouteIssue struct {
	detail winroute.Detail
	cause  error
}

func (e windowsRouteIssue) Error() string { return "Windows " + e.detail.String() }
func (e windowsRouteIssue) Unwrap() error { return e.cause }

func routeIssue(stage string, index uint32, cause error) error {
	var errno syscall.Errno
	errors.As(cause, &errno)
	return windowsRouteIssue{winroute.Detail{Stage: stage, Index: index, Code: uint32(errno)}, cause}
}
