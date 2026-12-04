//go:build !windows

package main

import "errors"

func collectPerformance() (PerformanceSample, error) {
	return PerformanceSample{}, errors.New("native performance collector unavailable on this OS; use synthetic fixture")
}
