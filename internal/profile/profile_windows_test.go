package profile

import (
	"strings"
	"testing"
)

func TestPreloadSafeModeAndDocumentStartScript(t *testing.T) {
	script := UserscriptPayload{
		ID:     "undo.user.js",
		Name:   "Undo",
		RunAt:  RunAtDocumentStart,
		Code:   "window.__testDocumentStart = true;",
		Hash:   HashUserscript("window.__testDocumentStart = true;"),
		Grants: []string{"none"},
	}
	for _, safe := range []bool{false, true} {
		w := &worker{theme: ThemeDark, safeMode: safe, userscripts: []UserscriptPayload{script}}
		preload := w.preload()
		want := "window.__workspaceSafeMode = false;"
		if safe {
			want = "window.__workspaceSafeMode = true;"
		}
		if !strings.Contains(preload, want) {
			t.Fatalf("preload missing %q", want)
		}
		if strings.Contains(preload, "__workspaceFeatures") {
			t.Fatal("preload still exposes __workspaceFeatures")
		}
		if !strings.Contains(preload, `window.__workspaceAppearance = {"theme":"dark"};`) {
			t.Fatal("preload theme was not preserved")
		}
		hasScript := strings.Contains(preload, "window.__testDocumentStart = true;")
		if safe == hasScript {
			t.Fatalf("safe mode %v document-start script presence = %v", safe, hasScript)
		}
	}
}

func TestSafeModeIgnoresUserscriptChangesAfterStartup(t *testing.T) {
	w := &worker{safeMode: true}
	scripts := []UserscriptPayload{{ID: "undo.user.js", RunAt: RunAtDocumentStart, Code: "console.log(1)"}}
	if w.setUserscripts(scripts) {
		t.Fatal("safe mode accepted a userscript change")
	}
	if len(w.userscripts) != 0 {
		t.Fatalf("safe mode stored userscripts: %+v", w.userscripts)
	}

	w.safeMode = false
	if !w.setUserscripts(scripts) {
		t.Fatal("normal mode rejected a userscript change")
	}
	if len(w.userscripts) != 1 || w.userscripts[0].ID != "undo.user.js" {
		t.Fatalf("userscripts not updated: %+v", w.userscripts)
	}
}
