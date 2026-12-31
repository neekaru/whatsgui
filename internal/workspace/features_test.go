package workspace

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestFeatureSettingsPersist(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("APPDATA", t.TempDir())
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	workspace, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if got := workspace.Features(); got != (FeatureSettings{}) {
		t.Fatalf("default features = %+v, want zero", got)
	}
	want := FeatureSettings{UndoSend: true, SortDownloads: true, ShowShortcut: "CmdOrCtrl+Shift+W"}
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
