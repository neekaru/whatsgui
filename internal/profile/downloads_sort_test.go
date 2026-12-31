package profile

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestDownloadCategoryAndSortedDir(t *testing.T) {
	cases := map[string]string{
		"laporan.pdf":      "Dokumen",
		"foto.JPG":         "Gambar",
		"klip.mp4":         "Video",
		"pesan suara.ogg":  "Audio",
		"arsip.zip":        "Arsip",
		"tanpa ekstensi":   "Lainnya",
		"aneh.xyz":         "Lainnya",
		"spreadsheet.xlsx": "Dokumen",
	}
	for name, want := range cases {
		if got := downloadCategory(name); got != want {
			t.Errorf("downloadCategory(%q) = %q, want %q", name, got, want)
		}
	}

	d := &downloadManager{}
	if got := d.sortedDir(`C:\Downloads`, "laporan.pdf"); got != `C:\Downloads` {
		t.Fatalf("sorting off must keep the base folder, got %q", got)
	}
	d.setSortByType(true)
	if got := d.sortedDir(`C:\Downloads`, "laporan.pdf"); got != filepath.Join(`C:\Downloads`, "Dokumen") {
		t.Fatalf("sortedDir = %q", got)
	}
}

func TestChatFolderAndTargetDir(t *testing.T) {
	for name, want := range map[string]string{
		"Budi Santoso": "Budi Santoso",
		`Grupo: A/B?`:  "Grupo AB",
		"   ":          "",
		"\n":           "",
		"CON":          "chat-CON",
		"nul":          "chat-nul",
		"COM1":         "chat-COM1",
	} {
		if got := chatFolder(name); got != want {
			t.Errorf("chatFolder(%q) = %q, want %q", name, got, want)
		}
	}
	dm := &downloadManager{}
	dm.setChatName(func() string { return "Tim HR" })
	dm.setSortByType(true)
	if got := dm.targetDir(`C:\Downloads`, "laporan.pdf"); got != filepath.Join(`C:\Downloads`, "Dokumen") {
		t.Fatalf("type sorting dir = %q", got)
	}
	dm.setSortByChat(true)
	if got := dm.targetDir(`C:\Downloads`, "laporan.pdf"); got != filepath.Join(`C:\Downloads`, "Tim HR") {
		t.Fatalf("chat sorting dir = %q", got)
	}
}

func TestDownloadSortingPromptEchoesBaseDirOnce(t *testing.T) {
	dir := t.TempDir()
	dm := newDownloadManager(func(Message) error { return nil }, filepath.Join(dir, "downloads.json"))
	dm.dir = dir
	dm.setSortByType(true)

	var prompt DownloadPrompt
	dm.setConfirm(func(req DownloadPrompt) downloadDecision {
		prompt = req
		return downloadDecision{Accept: true, Dir: req.Dir, Name: req.Name}
	})
	ev := &mygo.DownloadEvent{URL: "https://web.whatsapp.com/a", SuggestedName: "laporan.pdf"}
	dm.begin(ev)
	want := filepath.Join(dir, "Dokumen", "laporan.pdf")
	if prompt.Dir != dir || prompt.Path != want || ev.Path != want {
		t.Fatalf("prompt.Dir=%q prompt.Path=%q ev.Path=%q, want base=%q path=%q", prompt.Dir, prompt.Path, ev.Path, dir, want)
	}

	alt := filepath.Join(dir, "khusus")
	dm.setConfirm(func(req DownloadPrompt) downloadDecision {
		return downloadDecision{Accept: true, Dir: alt, Name: "foto.jpg"}
	})
	ev2 := &mygo.DownloadEvent{URL: "https://web.whatsapp.com/b", SuggestedName: "foto.jpg"}
	dm.begin(ev2)
	want2 := filepath.Join(alt, "Gambar", "foto.jpg")
	if ev2.Path != want2 {
		t.Fatalf("ev.Path=%q, want %q", ev2.Path, want2)
	}
}
