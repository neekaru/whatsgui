package workspace

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestProfileThemeOverridePersists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("APPDATA", t.TempDir())
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	ws, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	id := ws.data.Tabs[0].ID
	if _, err := ws.SetProfileTheme(id, "dark"); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.SetProfileTheme(id, "blue"); err == nil {
		t.Fatal("invalid theme accepted")
	}
	reopened, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.data.Tabs[0].Theme; got != "dark" {
		t.Fatalf("theme = %q, want dark", got)
	}
	if _, err := reopened.SetProfileTheme(id, ""); err != nil {
		t.Fatal(err)
	}
	if reopened.data.Tabs[0].Theme != "" {
		t.Fatal("clearing theme failed")
	}
}
