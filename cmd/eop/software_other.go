//go:build !windows

package main

import "errors"

func collectSoftware() (SoftwareSnapshot, error) {
	return SoftwareSnapshot{}, errors.New("native software collection is Windows-only")
}
