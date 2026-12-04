//go:build !windows

package main

import "errors"

func collectWindowsEvents() ([]byte, error) {
	return nil, errors.New("Windows collector unavailable on this OS; use synthetic fixture only")
}

func collectApplicationEvents() ([]byte, error) {
	return nil, errors.New("Windows Application collector unavailable on this OS; use synthetic fixture only")
}
