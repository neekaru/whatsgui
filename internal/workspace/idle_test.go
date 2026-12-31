package workspace

import (
	"testing"
	"time"
)

func TestIdleVictims(t *testing.T) {
	now := time.Now()
	lastUsed := map[string]time.Time{
		"old": now.Add(-20 * time.Minute),
		"new": now.Add(-5 * time.Minute),
	}
	running := map[string]*profileProcess{
		"old":    {},
		"new":    {},
		"active": {},
		"fresh":  {},
	}
	got := idleVictims(now, "active", lastUsed, running, 15*time.Minute)
	if len(got) != 1 || got[0] != "old" {
		t.Fatalf("victims = %v, want [old]", got)
	}
}
