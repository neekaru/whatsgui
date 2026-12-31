package workspace

import (
	"testing"

	"whatsappgui-new/internal/profile"
)

func TestDocumentStartReloadTracking(t *testing.T) {
	undo := profile.UserscriptPayload{ID: "undo.user.js", RunAt: profile.RunAtDocumentStart, Code: "one"}
	undoEdited := profile.UserscriptPayload{ID: "undo.user.js", RunAt: profile.RunAtDocumentStart, Code: "two"}
	compact := profile.UserscriptPayload{ID: "compact.user.js", RunAt: profile.RunAtDocumentStart, Code: "compact"}
	end := profile.UserscriptPayload{ID: "end.user.js", RunAt: profile.RunAtDocumentEnd, Code: "end"}

	baseKey := documentStartKey([]profile.UserscriptPayload{undo, end})
	if got := documentStartKey([]profile.UserscriptPayload{undo, {ID: end.ID, RunAt: end.RunAt, Code: "changed"}}); got != baseKey {
		t.Fatalf("non-document-start change affected reload key: %q != %q", got, baseKey)
	}
	for name, payloads := range map[string][]profile.UserscriptPayload{
		"added":   {undo, compact, end},
		"removed": {end},
		"edited":  {undoEdited, end},
	} {
		if got := documentStartKey(payloads); got == baseKey {
			t.Fatalf("%s document-start script did not change reload key", name)
		}
	}

	process := &profileProcess{docStartLoaded: baseKey, docStartLatest: baseKey}
	if process.documentStartReloadNeeded() {
		t.Fatal("fresh worker was marked for restart")
	}
	process.docStartLatest = documentStartKey([]profile.UserscriptPayload{undoEdited, end})
	if !process.documentStartReloadNeeded() {
		t.Fatal("changed document-start scripts did not mark the worker reload")
	}
	process.docStartLatest = baseKey
	if process.documentStartReloadNeeded() {
		t.Fatal("reverting document-start scripts left the worker dirty")
	}
}
