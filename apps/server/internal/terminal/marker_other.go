//go:build !linux

package terminal

import "syscall"

// Without /proc the children that left the process group cannot be found again: Stop
// and Kill reach the process group only.
func markedPids(string) []int { return nil }

func signalMarked(string, syscall.Signal) {}
