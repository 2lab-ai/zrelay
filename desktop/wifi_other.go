//go:build !darwin

package main

import (
	"context"
	"os"
)

func wifiEntry([]string) (bool, error) { return true, os.ErrInvalid }

func menuRouters(context.Context) gatewayTable { return nil }

func newMacMenu(string) (*macMenu, error) { return nil, nil }

func menuFailureCode(error, bool) string { return "failure routes" }
