//go:build !windows

package main

import "errors"

func collectDrivers() (DriverSnapshot, error) {
	return DriverSnapshot{}, errors.New("native PnP driver inventory is Windows-only")
}
