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
	var route windowsRouteIssue
	switch {
	case errors.As(err, &adapter):
		return "failure adapter"
	case errors.As(err, &route):
		return "failure routes " + route.detail.String()
	case errors.Is(err, routeDNSError):
		return "failure dns"
	default:
		return "failure routes"
	}
}
