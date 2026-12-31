package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneProfileCacheKeepsSessionData(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "WebView2", "EBWebView")
	cacheDir := filepath.Join(base, "Default", "Cache")
	sessionDir := filepath.Join(base, "Default", "IndexedDB")
	for _, d := range []string{cacheDir, sessionDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().AddDate(0, 0, -40)
	oldCache := filepath.Join(cacheDir, "old.bin")
	newCache := filepath.Join(cacheDir, "new.bin")
	oldSession := filepath.Join(sessionDir, "old.db")
	for _, f := range []string{oldCache, newCache, oldSession} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{oldCache, oldSession} {
		if err := os.Chtimes(f, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneProfileCache(dir, time.Now().AddDate(0, 0, -30)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldCache); !os.IsNotExist(err) {
		t.Fatalf("old cache file should be removed: %v", err)
	}
	if _, err := os.Stat(newCache); err != nil {
		t.Fatalf("fresh cache file should stay: %v", err)
	}
	if _, err := os.Stat(oldSession); err != nil {
		t.Fatalf("session data must never be pruned: %v", err)
	}
}
