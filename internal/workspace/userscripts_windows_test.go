package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	exampleuserscripts "whatsappgui-new/examples/userscripts"
)

func TestUserscriptStoreLifecycle(t *testing.T) {
	root := t.TempDir()
	store := newUserscriptStore(filepath.Join(root, "userscripts"), filepath.Join(root, "userscripts.json"))

	list, err := store.list()
	if err != nil || len(list) != 0 {
		t.Fatalf("empty list = %+v, err = %v", list, err)
	}

	// Install bundled examples
	list, err = store.installExample(exampleUserscriptFilename, exampleuserscripts.PrivacyBlurExample)
	if err != nil || len(list) != 1 {
		t.Fatalf("install example = %+v, err = %v", list, err)
	}
	if !list[0].Enabled || !list[0].MatchesApp || list[0].ID != exampleUserscriptFilename {
		t.Fatalf("unexpected example entry: %+v", list[0])
	}

	// Installing example again should not duplicate it
	list, err = store.installExample(exampleUserscriptFilename, exampleuserscripts.PrivacyBlurExample)
	if err != nil || len(list) != 1 {
		t.Fatalf("re-install example created duplicate: %+v, err = %v", list, err)
	}

	// Install audio stickers example too (including @require subfolder assets)
	list, err = store.installExample(audioStickersExampleFilename, exampleuserscripts.AudioStickersExample)
	if err != nil || len(list) != 2 {
		t.Fatalf("install audio stickers example = %+v, err = %v", list, err)
	}
	payloads, err := store.activePayloads()
	if err != nil || len(payloads) != 2 {
		t.Fatalf("activePayloads with @require = %d, err = %v", len(payloads), err)
	}
	var foundAudio bool
	for _, p := range payloads {
		if p.ID == audioStickersExampleFilename {
			foundAudio = true
			if !strings.Contains(p.Code, "WAAS.mountUI") || !strings.Contains(p.Code, "wagui-sticker-chooser-root") {
				t.Fatalf("resolved @require bundle missing expected code")
			}
		}
	}
	if !foundAudio {
		t.Fatal("audio stickers payload missing")
	}

	// Save a custom script with explicit filename
	customCode := "// ==UserScript==\n// @name My Custom Script\n// @match https://web.whatsapp.com/*\n// ==/UserScript==\nconsole.log('ok');\n"
	list, err = store.create("My Custom Script.user.js", customCode)
	if err != nil || len(list) != 3 {
		t.Fatalf("create custom = %+v, err = %v", list, err)
	}

	// Toggle custom script off
	list, err = store.setEnabled("my-custom-script.user.js", false)
	if err != nil {
		t.Fatalf("setEnabled: %v", err)
	}
	payloads, err = store.activePayloads()
	if err != nil || len(payloads) != 2 {
		t.Fatalf("activePayloads = %+v, err = %v", payloads, err)
	}

	// Import a file from disk (including collision handling)
	importPath := filepath.Join(root, "my-custom-script.user.js")
	if err := os.WriteFile(importPath, []byte("console.log('imported');"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err = store.importFiles([]string{importPath})
	if err != nil || len(list) != 4 {
		t.Fatalf("importFiles = %+v, err = %v", list, err)
	}

	// Delete custom script
	list, err = store.remove("my-custom-script.user.js")
	if err != nil || len(list) != 3 {
		t.Fatalf("remove = %+v, err = %v", list, err)
	}

	// Reject path traversal in @require
	badScript := "// ==UserScript==\n// @name Bad Require\n// @require ../outside.js\n// ==/UserScript==\nconsole.log(1);\n"
	if _, err := store.save("", badScript); err != nil {
		t.Fatalf("save badScript: %v", err)
	}
	if _, err := store.activePayloads(); err == nil {
		t.Fatal("expected @require path traversal error")
	}
}

func TestInstallExamplePreservesExistingScript(t *testing.T) {
	root := t.TempDir()
	store := newUserscriptStore(filepath.Join(root, "userscripts"), filepath.Join(root, "userscripts.json"))
	modified := "// customized by the user\nconsole.log('keep me');\n"
	if err := os.MkdirAll(store.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.dir, undoSendExampleFilename), []byte(modified), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.setEnabled(undoSendExampleFilename, false); err != nil {
		t.Fatal(err)
	}

	list, err := store.installExample(undoSendExampleFilename, exampleuserscripts.UndoSendExample)
	if err != nil || len(list) != 1 {
		t.Fatalf("install over existing = %+v, err = %v", list, err)
	}
	if list[0].Code != modified || list[0].Enabled {
		t.Fatalf("existing script was overwritten or enabled: %+v", list[0])
	}
}

func TestMigrateFeaturesInstallsOnlyEnabledToggles(t *testing.T) {
	root := t.TempDir()
	store := newUserscriptStore(filepath.Join(root, "userscripts"), filepath.Join(root, "userscripts.json"))
	data := []byte(`{
		"undoSend": true,
		"privacyBlur": false,
		"focusMode": true,
		"hideMutedStatus": true,
		"compactChatList": true,
		"webRTCShield": false,
		"sortDownloads": true
	}`)
	if err := store.migrateFeatures(data); err != nil {
		t.Fatal(err)
	}
	list, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		undoSendExampleFilename:        exampleuserscripts.UndoSendExample,
		focusModeExampleFilename:       exampleuserscripts.FocusModeExample,
		hideMutedStatusExampleFilename: exampleuserscripts.HideMutedStatusExample,
		compactChatListExampleFilename: exampleuserscripts.CompactChatListExample,
	}
	if len(list) != len(want) {
		t.Fatalf("migrated scripts = %d, want %d: %+v", len(list), len(want), list)
	}
	for _, script := range list {
		if !script.Enabled || script.Code != want[script.ID] {
			t.Fatalf("unexpected migrated script %s: enabled=%v codeMatch=%v", script.ID, script.Enabled, script.Code == want[script.ID])
		}
	}
	payloads, err := store.activePayloads()
	if err != nil || len(payloads) != len(want) {
		t.Fatalf("active payloads = %d, err = %v", len(payloads), err)
	}
	if err := store.migrateFeatures([]byte(`not json`)); err == nil {
		t.Fatal("invalid features JSON should fail")
	}

	disabledRoot := t.TempDir()
	disabledStore := newUserscriptStore(filepath.Join(disabledRoot, "userscripts"), filepath.Join(disabledRoot, "userscripts.json"))
	if err := disabledStore.migrateFeatures([]byte(`{
		"undoSend": false,
		"privacyBlur": false,
		"focusMode": false,
		"hideMutedStatus": false,
		"compactChatList": false,
		"webRTCShield": false,
		"sortDownloads": true
	}`)); err != nil {
		t.Fatal(err)
	}
	if list, err := disabledStore.list(); err != nil || len(list) != 0 {
		t.Fatalf("disabled toggles installed scripts: %+v, err = %v", list, err)
	}
}

func TestMigrateFeaturesPreservesCollisionsDisabledAndDeletions(t *testing.T) {
	root := t.TempDir()
	store := newUserscriptStore(filepath.Join(root, "userscripts"), filepath.Join(root, "userscripts.json"))
	if err := os.MkdirAll(store.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A disabled existing file must stay disabled and untouched.
	disabledCode := "// custom undo\n"
	if err := os.WriteFile(filepath.Join(store.dir, undoSendExampleFilename), []byte(disabledCode), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.setEnabled(undoSendExampleFilename, false); err != nil {
		t.Fatal(err)
	}
	// A manually placed file without state must not be overwritten or recorded.
	unrecordedCode := "// custom focus\n"
	if err := os.WriteFile(filepath.Join(store.dir, focusModeExampleFilename), []byte(unrecordedCode), 0o600); err != nil {
		t.Fatal(err)
	}

	data := []byte(`{"undoSend":true,"focusMode":true,"privacyBlur":true,"webRTCShield":true}`)
	if err := store.migrateFeatures(data); err != nil {
		t.Fatal(err)
	}
	list, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]Userscript, len(list))
	for _, script := range list {
		byID[script.ID] = script
	}
	if got := byID[undoSendExampleFilename]; got.Code != disabledCode || got.Enabled {
		t.Fatalf("disabled collision changed: %+v", got)
	}
	if got := byID[focusModeExampleFilename]; got.Code != unrecordedCode {
		t.Fatalf("unrecorded collision overwritten: %+v", got)
	}
	if got := byID[privacyBlurExampleFilename]; !got.Enabled || got.Code != exampleuserscripts.PrivacyBlurAutoExample {
		t.Fatalf("missing enabled script not migrated: %+v", got)
	}
	if got := byID[webrtcShieldExampleFilename]; !got.Enabled || got.Code != exampleuserscripts.WebRTCShieldExample {
		t.Fatalf("missing WebRTC script not migrated: %+v", got)
	}
	store.mu.Lock()
	state, err := store.loadStateLocked()
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := state[focusModeExampleFilename]; ok {
		t.Fatal("collision with unrecorded file should not change state")
	}
	if state[undoSendExampleFilename] {
		t.Fatal("disabled collision was enabled in state")
	}

	// A modified migrated script stays modified on another migration pass.
	modified := "// edited undo-send\n"
	if _, err := store.save(undoSendExampleFilename, modified); err != nil {
		t.Fatal(err)
	}
	if _, err := store.setEnabled(undoSendExampleFilename, false); err != nil {
		t.Fatal(err)
	}
	if err := store.migrateFeatures(data); err != nil {
		t.Fatal(err)
	}
	list, err = store.list()
	if err != nil {
		t.Fatal(err)
	}
	for _, script := range list {
		if script.ID == undoSendExampleFilename && (script.Code != modified || script.Enabled) {
			t.Fatalf("disabled edited script changed after migration: %+v", script)
		}
	}

	// Deleting a migrated script keeps it deleted on later migration passes.
	if _, err := store.remove(privacyBlurExampleFilename); err != nil {
		t.Fatal(err)
	}
	if err := store.migrateFeatures(data); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.dir, privacyBlurExampleFilename)); !os.IsNotExist(err) {
		t.Fatalf("deleted migrated script was recreated: stat err = %v", err)
	}
	list, err = store.list()
	if err != nil {
		t.Fatal(err)
	}
	for _, script := range list {
		if script.ID == privacyBlurExampleFilename {
			t.Fatalf("deleted script returned to list: %+v", script)
		}
	}
}

type testWriteCloser struct {
	*bytes.Buffer
}

func (testWriteCloser) Close() error { return nil }

func TestBroadcastUserscriptsHonorsSafeMode(t *testing.T) {
	root := t.TempDir()
	store := newUserscriptStore(filepath.Join(root, "userscripts"), filepath.Join(root, "userscripts.json"))
	list, err := store.installExample(undoSendExampleFilename, exampleuserscripts.UndoSendExample)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		safeMode bool
	}{
		{name: "safe mode", safeMode: true},
		{name: "normal mode", safeMode: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			workspace := &Workspace{
				userscripts: store,
				safeMode:    tc.safeMode,
				processes: map[string]*profileProcess{
					"profile": {input: testWriteCloser{&output}},
				},
			}
			if err := workspace.broadcastUserscripts(list); err != nil {
				t.Fatal(err)
			}
			if tc.safeMode {
				if output.Len() != 0 {
					t.Fatalf("safe mode wrote userscript command: %s", output.String())
				}
				return
			}
			if !strings.Contains(output.String(), `"action":"userscripts"`) ||
				!strings.Contains(output.String(), undoSendExampleFilename) {
				t.Fatalf("normal mode did not broadcast userscripts: %s", output.String())
			}
		})
	}
}
