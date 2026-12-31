package workspace

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"whatsappgui-new/internal/profile"
)

func TestTabPersistenceAndValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("APPDATA", t.TempDir())
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	workspace, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	first := workspace.data.Tabs[0]
	second := newTab("Bisnis")
	if first.ID == second.ID || workspace.profileDir(first.ID) == workspace.profileDir(second.ID) {
		t.Fatal("dua akun harus memiliki direktori WebView2 berbeda")
	}
	workspace.data.Tabs = append(workspace.data.Tabs, second)
	workspace.data.ActiveID = second.ID
	if err := workspace.save(workspace.data); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Rename(second.ID, "  Tim penjualan  "); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Rename(second.ID, "\n "); err == nil {
		t.Fatal("nama kosong diterima")
	}
	if _, err := workspace.SetIcon(second.ID, "briefcase"); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.SetIcon(second.ID, "bad icon!"); err == nil {
		t.Fatal("ikon tidak valid diterima")
	}
	reopened, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if reopened.data.ActiveID != second.ID || reopened.data.Tabs[1].Name != "Tim penjualan" || reopened.data.Tabs[1].Icon != "briefcase" {
		t.Fatalf("identitas/nama/ikon/aktivasi tidak dipersist: %+v", reopened.data)
	}
	profileDir := workspace.profileDir(second.ID)
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileDir, "session"), []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := windows.UTF16PtrFromString(filepath.Join(profileDir, "session"))
	if err != nil {
		t.Fatal(err)
	}
	// Match WebView2's cache handle: readable, but not shareable for deletion.
	locked, err := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if locked != 0 {
			windows.CloseHandle(locked)
		}
	}()
	state, err := reopened.Remove(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if state.ActiveID != first.ID || len(state.Tabs) != 1 {
		t.Fatalf("tab tetangga tidak diaktifkan: %+v", state)
	}
	reopened, err = openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.deletedIDs) != 1 || reopened.deletedIDs[0] != second.ID || reopened.index(second.ID) >= 0 {
		t.Fatalf("profil terkunci harus tetap terhapus dan antrean cleanup dipersist: %+v", reopened)
	}
	if err := windows.CloseHandle(locked); err != nil {
		t.Fatal(err)
	}
	locked = 0
	if err := reopened.cleanupDeleted(); err != nil {
		t.Fatal(err)
	}
	afterCleanup, err := openWorkspace()
	if err != nil || len(afterCleanup.deletedIDs) != 0 {
		t.Fatalf("antrean tidak dibersihkan setelah lock lepas: %+v %v", afterCleanup, err)
	}
	if _, err := os.Stat(profileDir); !os.IsNotExist(err) {
		t.Fatalf("data tab yang dihapus masih ada: %v", err)
	}
	state, err = reopened.Remove(first.ID)
	if err != nil || len(state.Tabs) != 0 || state.ActiveID != "" {
		t.Fatalf("hapus tab terakhir: %+v %v", state, err)
	}
	reopened, err = openWorkspace()
	if err != nil || len(reopened.data.Tabs) != 0 {
		t.Fatalf("tab terakhir muncul kembali: %+v %v", reopened, err)
	}
	if profile.ValidID("../../profile") || profile.ValidID("AABBCCDDEEFF00112233445566778899") {
		t.Fatal("ID profil tidak aman diterima")
	}
	if err := os.WriteFile(reopened.file, []byte("not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openWorkspace(); err == nil {
		t.Fatal("konfigurasi rusak ditimpa diam-diam")
	}
}

func TestBackgroundProfilesWaitForActivePage(t *testing.T) {
	for _, outcome := range []string{"chat list ready", "worker exited", "timed out", "selection changed"} {
		t.Run(outcome, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// A tab removed during startup must not be recreated.
				initial := State{ActiveID: "active", Tabs: []Tab{{ID: "active"}, {ID: "next"}, {ID: "removed"}}}
				active := &profileProcess{
					chatReady: make(chan struct{}), done: make(chan struct{}),
					foregroundUntil: time.Now().Add(15 * time.Second),
				}
				next := &profileProcess{
					hwnd: 1, chatReady: make(chan struct{}), done: make(chan struct{}),
					foregroundUntil: time.Now().Add(15 * time.Second),
				}
				w := &Workspace{
					data:          State{ActiveID: "active", Tabs: initial.Tabs[:2]},
					processes:     map[string]*profileProcess{"active": active, "next": next},
					selectionWake: make(chan struct{}, 1),
				}
				finished := make(chan struct{})
				go func() {
					w.startBackgroundProfiles(initial)
					close(finished)
				}()
				synctest.Wait()
				select {
				case <-finished:
					t.Fatal("background startup did not wait for the active tab")
				default:
				}
				switch outcome {
				case "chat list ready":
					close(active.chatReady)
				case "worker exited":
					close(active.done)
				case "timed out":
					time.Sleep(15 * time.Second)
				case "selection changed":
					w.mu.Lock()
					state := w.snapshot()
					state.ActiveID = "next"
					w.setSelection(state)
					w.mu.Unlock()
					synctest.Wait()
					// The queue must stop waiting for the original tab without
					// getting ahead of the newly selected tab.
					select {
					case <-finished:
						t.Fatal("background startup did not wait for the new selection")
					default:
					}
					close(next.chatReady)
				}
				select {
				case <-finished:
				case <-time.After(time.Second):
					t.Fatal("background startup did not proceed")
				}
			})
		})
	}
}

func TestBackgroundProfileDoesNotBlockWorkspace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		initial := State{ActiveID: "active", Tabs: []Tab{{ID: "active"}, {ID: "slow"}}}
		slow := &profileProcess{
			ready: make(chan struct{}), done: make(chan struct{}),
			deadline: time.Now().Add(30 * time.Second),
		}
		w := &Workspace{data: initial, processes: map[string]*profileProcess{"slow": slow}}
		finished := make(chan struct{})
		go func() {
			w.startBackgroundProfiles(initial)
			close(finished)
		}()
		synctest.Wait()
		select {
		case <-finished:
			t.Fatal("background startup did not wait for the worker window")
		default:
		}
		if !w.mu.TryLock() {
			t.Fatal("waiting for a background window blocked workspace actions")
		}
		delete(w.processes, "slow")
		w.mu.Unlock()
		close(slow.done)
		select {
		case <-finished:
		case <-time.After(time.Second):
			t.Fatal("removed worker still holds up background startup")
		}
	})
}

func TestProfileStatusDuringWorkerReplacement(t *testing.T) {
	p := &profileProcess{}
	w := &Workspace{
		data: State{Tabs: []Tab{{ID: "work"}}}, tray: newTrayState(""),
		processes: map[string]*profileProcess{"work": p}, waiting: make(map[string][]string),
	}
	updates := make(chan profileStatus, 1)
	status := profileStatus{unread: 1}
	status.publish(updates)
	status.unread = 2
	status.waiting = []string{"Chat"}
	status.publish(updates)
	w.applyProfileStatus("work", p, <-updates)
	w.processes["work"] = &profileProcess{}
	w.applyProfileStatus("work", p, profileStatus{})
	got := w.snapshot()
	if got.Tabs[0].Unread != 2 || w.tray.unread != 2 || len(got.Waiting) != 1 || got.Waiting[0].Chat != "Chat" {
		t.Fatalf("late updates from old worker replaced current status: %+v", got)
	}
}

func TestWorkspaceCloseDrainsProfilesTogether(t *testing.T) {
	w := &Workspace{tray: newTrayState(""), processes: make(map[string]*profileProcess)}
	draining := make(chan struct{}, 2)
	release, cancel := context.WithCancel(t.Context())
	defer cancel()
	for _, id := range []string{"first", "second"} {
		reader, writer := io.Pipe()
		t.Cleanup(func() { writer.Close() })
		p := &profileProcess{input: writer, done: make(chan struct{})}
		w.processes[id] = p
		go func() {
			_, _ = io.Copy(io.Discard, reader)
			_ = reader.Close()
			draining <- struct{}{}
			<-release.Done()
			close(p.done)
		}()
	}

	finished := make(chan struct{})
	go func() {
		w.close()
		close(finished)
	}()
	deadline := time.After(5 * time.Second)
	for range 2 {
		select {
		case <-draining:
		case <-deadline:
			t.Fatal("profiles did not both start shutting down before either finished")
		}
	}
	select {
	case <-finished:
		t.Fatal("workspace quit before the profiles finished")
	default:
	}
	cancel()
	select {
	case <-finished:
	case <-deadline:
		t.Fatal("workspace did not quit after the profiles finished")
	}
}

func TestWindowFitsWorkArea(t *testing.T) {
	for _, tc := range []struct {
		name               string
		bounds, area, want mygo.Rectangle
	}{
		{"short screen", mygo.Rectangle{X: 43, Y: -46, Width: 1280, Height: 860}, mygo.Rectangle{Width: 1366, Height: 728}, mygo.Rectangle{X: 43, Width: 1280, Height: 728}},
		{"restored above screen", mygo.Rectangle{X: 100, Y: -80, Width: 960, Height: 640}, mygo.Rectangle{Y: 40, Width: 1920, Height: 1040}, mygo.Rectangle{X: 100, Y: 40, Width: 960, Height: 640}},
		{"left monitor", mygo.Rectangle{X: -2000, Y: 100, Width: 1280, Height: 860}, mygo.Rectangle{X: -1920, Width: 1920, Height: 1040}, mygo.Rectangle{X: -1920, Y: 100, Width: 1280, Height: 860}},
		{"visible position preserved", mygo.Rectangle{X: 200, Y: 100, Width: 960, Height: 640}, mygo.Rectangle{Width: 1920, Height: 1040}, mygo.Rectangle{X: 200, Y: 100, Width: 960, Height: 640}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fitWorkArea(tc.bounds, tc.area); got != tc.want {
				t.Fatalf("window bounds = %+v; want %+v", got, tc.want)
			}
		})
	}
}

func TestWorkspaceMigratesAllProfileData(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	w, err := openWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	id := w.data.Tabs[0].ID
	canonical := filepath.Join(os.Getenv("LOCALAPPDATA"), mygo.App.Name(), "profiles", id)
	local := legacyProfileDirectory(profileName(id))
	roaming := legacySettingsDirectory(profileName(id))
	if err := os.MkdirAll(filepath.Join(local, "WebView2", "EBWebView"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(roaming, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join("WebView2", "EBWebView", "Cookies"): "signed-in session",
		"downloads.json": `{"dir":"C:\\Downloads","items":[]}`,
	}
	for file, content := range files {
		oldRoot := local
		if file == "downloads.json" {
			oldRoot = roaming
		}
		if err := os.WriteFile(filepath.Join(oldRoot, file), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for launch := range 2 {
		w, err = openWorkspace()
		if err != nil {
			t.Fatalf("startup %d: %v", launch+1, err)
		}
		for file, content := range files {
			if got, err := os.ReadFile(filepath.Join(canonical, file)); err != nil || string(got) != content {
				t.Fatalf("startup %d lost %s: %q, %v", launch+1, file, got, err)
			}
		}
		for _, root := range []string{local, roaming} {
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatalf("legacy directory remains: %s, %v", root, err)
			}
		}
		if launch == 0 {
			// Simulate native MyGo recreating its unused default directory.
			if err := os.MkdirAll(filepath.Join(local, "WebView2"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Pending deletion must also clear old roaming data, not just WebView2.
	if err := os.MkdirAll(roaming, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roaming, "settings.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Remove(id); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{w.profileDir(id), roaming} {
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatalf("deleted profile still has data: %s, %v", root, err)
		}
	}
}
