package profile

import (
	"testing"
	"time"
)

func TestReloadDelayBacksOffAndCaps(t *testing.T) {
	want := []time.Duration{
		5 * time.Second,
		10 * time.Second,
		20 * time.Second,
		40 * time.Second,
		60 * time.Second,
		60 * time.Second,
	}
	for i, expected := range want {
		if got := reloadDelay(i + 1); got != expected {
			t.Errorf("reloadDelay(%d) = %v, want %v", i+1, got, expected)
		}
	}
}
