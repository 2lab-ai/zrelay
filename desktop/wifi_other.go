//go:build !darwin

package main

import (
	"context"
	"errors"
	"os"
)

func wifiEntry([]string) (bool, error) { return true, os.ErrInvalid }

func menuRouters(context.Context) gatewayTable { return nil }

func newMacMenu(string) (*macMenu, error) { return nil, nil }

func menuFailureCode(err error) string {
	var adapter adapterError
	switch {
	case errors.As(err, &adapter):
		return "failure adapter"
	case errors.Is(err, routeDNSError):
		return "failure dns"
	default:
		return "failure routes"
	}
}
