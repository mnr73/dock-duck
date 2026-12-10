//go:build linux

package terminal

import (
	"bytes"
	"os"
	"strconv"
	"syscall"
)

// markedPids lists the processes of this user whose environment carries
// DOCKDUCK_RUN=<marker>. Environments are fixed when a process starts, so this finds
// every descendant of a command we started, also those that left its process group.
// Best effort: a child that cleared its environment (`env -i`) cannot be found.
func markedPids(marker string) []int {
	if marker == "" {
		return nil
	}
	want := []byte("DOCKDUCK_RUN=" + marker)
	self := os.Getpid()
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []int
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/environ")
		if err != nil {
			continue // not ours (EACCES) or already gone
		}
		for _, kv := range bytes.Split(b, []byte{0}) {
			if bytes.Equal(kv, want) {
				out = append(out, pid)
				break
			}
		}
	}
	return out
}

func signalMarked(marker string, sig syscall.Signal) {
	for _, pid := range markedPids(marker) {
		_ = syscall.Kill(pid, sig)
	}
}
