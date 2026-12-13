package workspace

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"whatsappgui-new/internal/profile"
)

func TestProfileSoundIsolation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	mygo.App.SetPath(mygo.PathUserData, root)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	first, second := newTab("Kerja"), newTab("Pribadi")
	initial := &Workspace{file: filepath.Join(root, "tabs.json")}
	if err := initial.save(State{Tabs: []Tab{first, second}, ActiveID: second.ID}); err != nil {
		t.Fatal(err)
	}
	legacy := newNotificationSoundStore(root)
	for _, kind := range []string{profile.SoundKindMessage, profile.SoundKindCall} {
		src := filepath.Join(root, kind+".mp3")
		if err := os.WriteFile(src, []byte(kind), 0o600); err != nil {
			t.Fatal(err)
		}
		choice, err := legacy.pickFile(kind, src)
		if err != nil {
			t.Fatal(err)
		}
		next, err := legacy.get()
		if err != nil {
			t.Fatal(err)
		}
		if kind == profile.SoundKindCall {
			next.Call = choice
		} else {
			next.Message = choice
		}
		if _, err := legacy.set(next); err != nil {
			t.Fatal(err)
		}
	}

	w, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	for _, tab := range w.data.Tabs {
		out, err := os.CreateTemp(root, "commands")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { out.Close() })
		w.processes[tab.ID] = &profileProcess{input: out}
	}
	// The target is explicit, even if activation changed while a dialog was open.
	settings, err := w.GetNotificationSounds(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	settings.Message.Volume = 25
	settings.Call.Volume = 65
	settings.Volumes["sticker"] = 0
	if _, err := w.SetNotificationSounds(first.ID, settings); err != nil {
		t.Fatal(err)
	}
	var cmd profile.Command
	out := w.processes[first.ID].input.(*os.File)
	data, err := os.ReadFile(out.Name())
	if err != nil || json.Unmarshal(data, &cmd) != nil || cmd.Action != "sounds" || cmd.Sounds == nil {
		t.Fatalf("missing live sound update: %s, %v", data, err)
	}
	if cmd.Sounds.Message.Volume != 25 || cmd.Sounds.Call.Volume != 65 || cmd.Sounds.Volumes["sticker"] != 0 ||
		cmd.Sounds.Message.DataURL == "" || cmd.Sounds.Call.DataURL == "" {
		t.Fatalf("wrong live settings: %+v", cmd.Sounds)
	}
	settings.Message.Mode, settings.Message.FileName = profile.SoundModeDefault, ""
	settings.Call.Mode, settings.Call.FileName = profile.SoundModeDefault, ""
	if _, err := w.SetNotificationSounds(first.ID, settings); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{profile.SoundKindMessage, profile.SoundKindCall} {
		if got, err := w.NotificationSoundPreview(first.ID, kind, 0); err != nil || got != "" {
			t.Fatalf("removed %s still playable: %q, %v", kind, got, err)
		}
		if got, err := w.NotificationSoundPreview(second.ID, kind, 0); err != nil || got == "" {
			t.Fatalf("other profile lost %s: %q, %v", kind, got, err)
		}
	}
	if info, err := w.processes[second.ID].input.(*os.File).Stat(); err != nil || info.Size() != 0 {
		t.Fatal("sound update leaked to the other worker")
	}
	if _, err := w.SetNotificationSounds("../unknown", settings); err == nil {
		t.Fatal("accepted an unknown profile")
	}

	reopened, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	a := reopened.sounds[first.ID].payload()
	b := reopened.sounds[second.ID].payload()
	if a.Message.Mode != profile.SoundModeDefault || a.Call.Mode != profile.SoundModeDefault ||
		a.Message.Volume != 25 || a.Call.Volume != 65 || a.Volumes["sticker"] != 0 {
		t.Fatalf("first profile did not persist: %+v", a)
	}
	if b.Message.DataURL == "" || b.Call.DataURL == "" || b.Message.Volume != 100 ||
		b.Call.Volume != 100 || b.Volumes["sticker"] != 100 {
		t.Fatalf("second profile changed: %+v", b)
	}
}

func TestNotificationSoundStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	store := newNotificationSoundStore(dir)

	got, err := store.get()
	if err != nil {
		t.Fatalf("default get failed: %v", err)
	}
	if got.Message.Mode != profile.SoundModeDefault || got.Call.Mode != profile.SoundModeDefault {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	srcDir := t.TempDir()
	mp3Path := filepath.Join(srcDir, "ding.mp3")
	if err := os.WriteFile(mp3Path, []byte("fake-mp3-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	choice, err := store.pickFile(profile.SoundKindMessage, mp3Path)
	if err != nil {
		t.Fatal(err)
	}
	if store.payload().Message.Mode != profile.SoundModeDefault {
		t.Fatal("file selection changed playback before Apply")
	}
	if preview, err := store.customDataURL(profile.SoundKindMessage, choice.Selection); err != nil || preview == "" {
		t.Fatalf("draft preview = %q, %v", preview, err)
	}
	got.Message = choice
	updated, err := store.set(got)
	if err != nil || updated.Message.Selection != 0 {
		t.Fatalf("apply message failed: %+v, %v", updated, err)
	}
	if updated.Message.Mode != profile.SoundModeCustom || updated.Message.FileName != "ding.mp3" || updated.Message.MimeType != "audio/mpeg" {
		t.Fatalf("unexpected imported message choice: %+v", updated.Message)
	}

	preview, err := store.customDataURL(profile.SoundKindMessage, 0)
	if err != nil || !strings.HasPrefix(preview, "data:audio/mpeg;base64,") {
		t.Fatalf("customDataURL = %q, %v", preview, err)
	}

	updated.Message.Volume = 75
	updated.Call.Mode = profile.SoundModePreset
	updated.Call.Preset = "marimba"
	updated.Call.Volume = 60
	if _, err := store.set(updated); err != nil {
		t.Fatalf("set failed: %v", err)
	}

	reloaded := newNotificationSoundStore(dir)
	payload := reloaded.payload()
	if payload.Message.Mode != profile.SoundModeCustom || payload.Message.Volume != 75 || !strings.HasPrefix(payload.Message.DataURL, "data:audio/mpeg;base64,") {
		t.Fatalf("reloaded message payload = %+v", payload.Message)
	}
	if payload.Call.Mode != profile.SoundModePreset || payload.Call.Preset != "marimba" || payload.Call.Volume != 60 {
		t.Fatalf("reloaded call payload = %+v", payload.Call)
	}

	updated.Message.Mode, updated.Message.FileName = profile.SoundModeDefault, ""
	cleared, err := reloaded.set(updated)
	if err != nil {
		t.Fatalf("clearCustom failed: %v", err)
	}
	if cleared.Message.Mode != profile.SoundModeDefault || cleared.Message.FileName != "" {
		t.Fatalf("message not cleared: %+v", cleared.Message)
	}
	if dataURL, err := reloaded.customDataURL(profile.SoundKindMessage, 0); err != nil || dataURL != "" {
		t.Fatalf("cleared preview still present: %q, %v", dataURL, err)
	}
}

func TestNotificationSoundValidation(t *testing.T) {
	dir := t.TempDir()
	store := newNotificationSoundStore(dir)

	badExt := filepath.Join(t.TempDir(), "not-audio.txt")
	if err := os.WriteFile(badExt, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pickFile(profile.SoundKindMessage, badExt); err == nil {
		t.Fatal("accepted unsupported extension")
	}

	tooBig := filepath.Join(t.TempDir(), "huge.mp3")
	if err := os.WriteFile(tooBig, bytes.Repeat([]byte("A"), profile.MaxNotificationSoundBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pickFile(profile.SoundKindCall, tooBig); err == nil {
		t.Fatal("accepted oversized audio file")
	}
}

// A settings file written before Volumes existed still had a single
// stickerVolume; it must load as the "sticker" volume, and 0 must survive as
// mute instead of being read as "unset".
func TestNotificationSoundStoreMigratesStickerVolume(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notification-sounds.json")
	legacy := `{"message":{"mode":"default","preset":"chime","volume":100},"call":{"mode":"default","preset":"classic","volume":100},"stickerVolume":35}`
	if err := os.WriteFile(file, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	store := newNotificationSoundStore(dir)
	got, err := store.get()
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if got.Volumes["sticker"] != 35 {
		t.Fatalf("sticker volume = %d, want 35", got.Volumes["sticker"])
	}
	if got.StickerVolume != 0 {
		t.Fatalf("legacy key must be dropped after migration, got %d", got.StickerVolume)
	}

	got.Volumes["sticker"] = 0
	saved, err := store.set(got)
	if err != nil {
		t.Fatalf("set failed: %v", err)
	}
	if saved.Volumes["sticker"] != 0 {
		t.Fatalf("mute was not persisted: %+v", saved.Volumes)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "stickerVolume") {
		t.Fatalf("legacy key was written back: %s", raw)
	}
}
