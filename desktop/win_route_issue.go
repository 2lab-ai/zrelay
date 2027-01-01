package main

import (
	"errors"
	"runtime"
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

// tunnelEnded names an adapter that stopped while the tunnel was up, for
// example because another program disabled it. Its routes are gone with it.
func tunnelEnded(err error) error {
	if err == nil || runtime.GOOS != "windows" {
		return err
	}
	return routeIssue(winroute.Tunnel, 0, err)
}
