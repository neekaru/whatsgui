package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearchExportsIn(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("Tim HR-20260101-120000.000.txt", "Saya: halo tim\nMereka: Halo juga\n")
	write("Budi-20260102-080000.000.txt", "Saya: besok ketemu\n")
	write("catatan.md", "halo bukan txt")

	hits := searchExportsIn(dir, "HALO")
	if len(hits) != 2 {
		t.Fatalf("hits = %d, want 2: %+v", len(hits), hits)
	}
	if hits[0].Chat != "Tim HR" || hits[1].Chat != "Tim HR" {
		t.Fatalf("chats = %q, %q", hits[0].Chat, hits[1].Chat)
	}
	hits = searchExportsIn(dir, "besok")
	if len(hits) != 1 || hits[0].Chat != "Budi" {
		t.Fatalf("besok hits = %+v", hits)
	}
	if len(searchExportsIn(dir, "tidak-ada")) != 0 {
		t.Fatal("expected no hits")
	}
}
