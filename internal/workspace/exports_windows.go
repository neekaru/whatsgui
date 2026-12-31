package workspace

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"whatsappgui-new/internal/profile"

	"github.com/egoist/mygo"
)

// WaitingItem is one chat whose last visible message was sent by us.
type WaitingItem struct {
	ProfileID string `json:"profileId"`
	Profile   string `json:"profile"`
	Chat      string `json:"chat"`
}

// ExportHit is one matching line from an exported chat file.
type ExportHit struct {
	File string `json:"file"`
	Chat string `json:"chat"`
	Line string `json:"line"`
}

func (w *Workspace) setWaitingProfile(id string, names []string) {
	if len(names) > 100 {
		names = names[:100]
	}
	w.mu.Lock()
	if slices.Equal(w.waiting[id], names) {
		w.mu.Unlock()
		return
	}
	if len(names) == 0 {
		delete(w.waiting, id)
	} else {
		w.waiting[id] = append([]string(nil), names...)
	}
	state := w.snapshot()
	w.mu.Unlock()
	_ = WorkspaceChanged.Emit(w.window, state)
}

func (w *Workspace) exportAction(action string) error {
	w.mu.Lock()
	id := w.data.ActiveID
	if id == "" {
		w.mu.Unlock()
		return errNoActiveTab
	}
	if err := w.start(id); err != nil {
		w.mu.Unlock()
		return err
	}
	p := w.processes[id]
	w.mu.Unlock()
	if p == nil {
		return errNoActiveTab
	}
	return w.sendCommand(p, profile.Command{Action: action})
}

var errNoActiveTab = os.ErrNotExist

// ExportCurrentChat exports the chat open in the active profile.
func (w *Workspace) ExportCurrentChat() error { return w.exportAction("exportChat") }

// ExportAllChats exports up to 100 chats from the active profile one by one.
func (w *Workspace) ExportAllChats() error { return w.exportAction("exportAll") }

func exportsDir() string {
	base, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "exports")
}

// searchExportsIn scans exported text files for query, ignoring case.
func searchExportsIn(dir, query string) []ExportHit {
	hits := []ExportHit{}
	q := strings.ToLower(query)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return hits
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".txt") {
			continue
		}
		f, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		chat := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		// Strip the trailing -YYYYMMDD-HHMMSS.mmm timestamp.
		if i := strings.LastIndex(chat, "-"); i > 0 {
			chat = chat[:i]
		}
		if i := strings.LastIndex(chat, "-"); i > 0 {
			chat = chat[:i]
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 64*1024), 256*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.Contains(strings.ToLower(line), q) {
				hits = append(hits, ExportHit{File: filepath.Join(dir, entry.Name()), Chat: chat, Line: line})
				if len(hits) >= 100 {
					f.Close()
					return hits
				}
			}
		}
		f.Close()
	}
	return hits
}

// SearchExports searches all exported chat files for a keyword.
func (w *Workspace) SearchExports(query string) ([]ExportHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []ExportHit{}, nil
	}
	if len(query) > 200 {
		query = query[:200]
	}
	return searchExportsIn(exportsDir(), query), nil
}
