package workspace

import (
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"whatsappgui-new/internal/profile"
)

func TestDownloadsAreMergedPerProfile(t *testing.T) {
	w := &Workspace{data: State{Tabs: []Tab{{ID: "a", Name: "Kerja"}, {ID: "b", Name: "Pribadi"}}, ActiveID: "a"}}
	w.mergeDownload("a", profile.DownloadItem{
		ID: "1", Name: "laporan.pdf", Path: `C:\dl\laporan.pdf`, State: profile.DownloadActive,
		Received: 10, StartedAt: 100,
	}, `C:\dl`)
	w.mergeDownload("b", profile.DownloadItem{
		ID: "2", Name: "foto.jpg", Path: `C:\dl\foto.jpg`, State: profile.DownloadDone,
		Received: 20, Total: 0, StartedAt: 200,
	}, `D:\unduhan`)

	list := w.Downloads()
	if len(list) != 2 {
		t.Fatalf("unduhan = %+v", list)
	}
	// Newest first.
	if list[0].ID != "2" || list[0].ProfileName != "Pribadi" || list[1].ProfileName != "Kerja" {
		t.Fatalf("urutan/nama profil salah: %+v", list)
	}

	// A later report of the same download replaces it, it is not added twice.
	w.mergeDownload("a", profile.DownloadItem{
		ID: "1", Name: "laporan.pdf", Path: `C:\dl\laporan.pdf`, State: profile.DownloadFailed,
		Received: 30, Error: "terputus", StartedAt: 100,
	}, "")
	if list := w.Downloads(); len(list) != 2 {
		t.Fatalf("unduhan ganda: %+v", list)
	}
	item, err := w.findDownload("1")
	if err != nil || item.State != profile.DownloadFailed || item.Received != 30 || item.Error != "terputus" {
		t.Fatalf("perubahan unduhan hilang: %+v %v", item, err)
	}

	// The folder of a profile is kept for the UI.
	if got := w.DownloadDirectory(); got != `C:\dl` {
		t.Fatalf("folder unduhan = %q", got)
	}

	// Downloads of a removed profile leave the list.
	w.data.Tabs = w.data.Tabs[:1]
	if list := w.Downloads(); len(list) != 1 || list[0].ID != "1" {
		t.Fatalf("unduhan profil terhapus masih tampil: %+v", list)
	}
	if _, err := w.findDownload("2"); err == nil {
		t.Fatal("unduhan profil terhapus masih dapat dibuka")
	}
}

func TestDownloadPromptAndPreview(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "gambar.png")
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 800, 450))
	var seed uint32 = 1
	for i := 0; i < len(img.Pix); i += 4 {
		seed = 1664525*seed + 1013904223
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(seed>>24), byte(seed>>16), byte(seed>>8), 255
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	txtPath := filepath.Join(dir, "catatan.txt")
	if err := os.WriteFile(txtPath, []byte("halo"), 0o600); err != nil {
		t.Fatal(err)
	}

	worker := &profileProcess{}
	w := &Workspace{data: State{Tabs: []Tab{{ID: "a", Name: "Kerja"}}, ActiveID: "a"}, processes: map[string]*profileProcess{"a": worker}}
	w.queueDownloadPrompt("a", worker, profile.DownloadPrompt{
		ID: "p1", Name: "gambar.png", Dir: dir, Path: imgPath, Source: "web.whatsapp.com",
	})
	prompts := w.PendingDownloads()
	if len(prompts) != 1 || prompts[0].ProfileName != "Kerja" || prompts[0].Path != imgPath {
		t.Fatalf("prompt unduhan tidak tercatat: %+v", prompts)
	}
	w.clearDownloadPrompts("a")
	if len(w.PendingDownloads()) != 0 {
		t.Fatal("prompt unduhan tidak dibersihkan saat profil berhenti")
	}

	w.mergeDownload("a", profile.DownloadItem{
		ID: "img1", Name: "gambar.png", Path: imgPath, State: DownloadDone, StartedAt: 100,
	}, dir)
	w.mergeDownload("a", profile.DownloadItem{
		ID: "txt1", Name: "catatan.txt", Path: txtPath, State: DownloadDone, StartedAt: 200,
	}, dir)

	preview, err := w.DownloadPreview("img1")
	const prefix = "data:image/png;base64,"
	encoded, ok := strings.CutPrefix(preview, prefix)
	if err != nil || !ok {
		t.Fatalf("preview gambar tidak sesuai: %v", err)
	}
	cfg, err := png.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)))
	if err != nil || cfg.Width != 192 || cfg.Height != 108 {
		t.Fatalf("ukuran thumbnail = %dx%d, ingin 192x108: %v", cfg.Width, cfg.Height, err)
	}
	info, err := os.Stat(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	originalBytes := len(prefix) + base64.StdEncoding.EncodedLen(int(info.Size()))
	if len(preview) >= originalBytes/4 {
		t.Fatalf("thumbnail %d bytes masih terlalu besar dibanding data URL asli %d bytes", len(preview), originalBytes)
	}
	t.Logf("data URL gambar asli: %d bytes; thumbnail: %d bytes", originalBytes, len(preview))
	nonImgPreview, err := w.DownloadPreview("txt1")
	if err != nil || nonImgPreview != "" {
		t.Fatalf("berkas non-gambar seharusnya tidak menghasilkan data URL: %q %v", nonImgPreview, err)
	}

	largePath := filepath.Join(dir, "oversized.png")
	large, err := os.Create(largePath)
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(large, image.NewPaletted(image.Rect(0, 0, 4001, 4000), color.Palette{color.Black, color.White}))
	closeErr := large.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("writing oversized preview fixture: %v, close: %v", err, closeErr)
	}
	w.mergeDownload("a", profile.DownloadItem{
		ID: "large", Name: "oversized.png", Path: largePath, State: DownloadDone,
	}, dir)
	if preview, err := w.DownloadPreview("large"); err != nil || preview != "" {
		t.Fatalf("oversized image generated a preview (%d bytes), err=%v", len(preview), err)
	}
}
