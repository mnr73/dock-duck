package app

import "testing"

func TestIsLoopbackHost(t *testing.T) {
	for h, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "localhost": true, "127.0.0.5": true,
		"": false, "0.0.0.0": false, "::": false, "192.168.1.5": false, "example.com": false, "10.0.0.1": false,
	} {
		if got := IsLoopbackHost(h); got != want {
			t.Errorf("IsLoopbackHost(%q) = %v, want %v", h, got, want)
		}
	}
}
