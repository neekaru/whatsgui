package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func setupWorkspaceDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("APPDATA", t.TempDir())
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	return dir
}

func TestFeatureSettingsPersist(t *testing.T) {
	setupWorkspaceDir(t)

	workspace, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if got := workspace.Features(); got != (FeatureSettings{}) {
		t.Fatalf("default features = %+v, want zero", got)
	}
	want := FeatureSettings{SortDownloads: true, StartInTray: true, ShowShortcut: "CmdOrCtrl+Shift+W"}
	if err := workspace.SetFeatures(want); err != nil {
		t.Fatal(err)
	}
	reopened, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Features(); got != want {
		t.Fatalf("reloaded features = %+v, want %+v", got, want)
	}
}

func TestOpenWorkspaceMigratesLegacyFeatureToggles(t *testing.T) {
	dir := setupWorkspaceDir(t)
	featuresFile := filepath.Join(dir, "features.json")
	legacy := `{
  "undoSend": true,
  "privacyBlur": true,
  "focusMode": false,
  "hideMutedStatus": true,
  "compactChatList": false,
  "webRTCShield": true,
  "sortDownloads": true,
  "sortChatDownloads": true,
  "autoCleanupCache": true,
  "showShortcut": "CmdOrCtrl+Shift+W",
  "futureSetting": "keep"
}`
	if err := os.WriteFile(featuresFile, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	workspace, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	got := workspace.Features()
	if !got.SortDownloads || !got.SortChatDownloads || !got.AutoCleanupCache || got.ShowShortcut != "CmdOrCtrl+Shift+W" {
		t.Fatalf("native features lost during migration: %+v", got)
	}

	scripts, err := workspace.Userscripts()
	if err != nil {
		t.Fatal(err)
	}
	enabled := make(map[string]bool, len(scripts))
	for _, script := range scripts {
		enabled[script.ID] = script.Enabled
	}
	for _, id := range []string{
		undoSendExampleFilename,
		privacyBlurExampleFilename,
		hideMutedStatusExampleFilename,
		webrtcShieldExampleFilename,
	} {
		if !enabled[id] {
			t.Fatalf("legacy toggle did not migrate to enabled %s: %+v", id, scripts)
		}
	}

	rawData, err := os.ReadFile(featuresFile)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rawData, &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range legacyFeatureToggleKeys {
		if _, ok := raw[key]; ok {
			t.Fatalf("legacy key %q was not removed: %s", key, rawData)
		}
	}
	if string(raw["futureSetting"]) != `"keep"` || string(raw["sortDownloads"]) != "true" {
		t.Fatalf("other settings lost while removing legacy keys: %s", rawData)
	}
}

func TestLegacyFeatureMigrationFailureKeepsSettingsFile(t *testing.T) {
	dir := setupWorkspaceDir(t)
	featuresFile := filepath.Join(dir, "features.json")
	original := `{"undoSend":true,"sortDownloads":true,"futureSetting":"keep"}`
	if err := os.WriteFile(featuresFile, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "userscripts.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	workspace, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if got := workspace.Features(); !got.SortDownloads {
		t.Fatalf("features were reset after migration failure: %+v", got)
	}
	data, err := os.ReadFile(featuresFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != original {
		t.Fatalf("features.json changed after migration failure: %s", data)
	}
}
