//go:build !darwin

package main

import "golang.zx2c4.com/wireguard/tun"

func quickDevice(d tun.Device) tun.Device { return d }
