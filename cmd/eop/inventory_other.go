//go:build !windows

package main

import "errors"

func collectInventory() (InventorySnapshot, error) {
	return InventorySnapshot{}, errors.New("native inventory unavailable on this OS")
}
