package workspace

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"whatsappgui-new/internal/profile"
	"whatsappgui-new/internal/win32"

	"github.com/egoist/mygo"
)

type Tab struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
	// Theme overrides the app's theme for this profile only: "", light or dark.
	Theme string `json:"theme,omitempty"`
	// Unread is WhatsApp's aggregate of the chats with unread messages, as
	// its page title reports them. It is runtime state: loading tabs.json
	// clears it, so a count from the last run never shows.
	Unread int `json:"unread"`
}

type State struct {
	Tabs     []Tab         `json:"tabs"`
	ActiveID string        `json:"activeId"`
	Waiting  []WaitingItem `json:"waiting"`
}

// FeatureSettings are optional behaviours the workspace applies to every
// profile. They live in features.json beside tabs.json.
type FeatureSettings struct {
	SortDownloads     bool   `json:"sortDownloads"`
	AutoCleanupCache  bool   `json:"autoCleanupCache"`
	DisableGpu        bool   `json:"disableGpu"`
	ProcessPerSite    bool   `json:"processPerSite"`
	ShowShortcut      string `json:"showShortcut"`
	Proxy             string `json:"proxy"`
	SortChatDownloads bool   `json:"sortChatDownloads"`
	UnloadIdle        bool   `json:"unloadIdle"`
	StartInTray       bool   `json:"startInTray"`
}

var legacyFeatureToggleKeys = []string{
	"undoSend", "privacyBlur", "focusMode",
	"hideMutedStatus", "compactChatList", "webRTCShield",
}

type Bounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Scale  float64 `json:"scale"`
}

var WorkspaceChanged = mygo.NewEvent[State]("workspaceChanged")
var WorkerError = mygo.NewEvent[string]("workerError")

type profileProcess struct {
	attachMu        sync.Mutex // serializes native attachment outside Workspace.mu
	cmd             *exec.Cmd
	input           io.WriteCloser
	hwnd            uintptr
	done            chan struct{}
	chatReady       chan struct{}
	ready           chan struct{}
	readyHWND       uintptr // published by closing ready; hwnd is set only after attaching
	deadline        time.Time
	foregroundUntil time.Time // guarded by Workspace.mu, like hwnd
	docStartLoaded  string    // document-start userscript key baked into the worker's preload
	docStartLatest  string    // updated by broadcastUserscripts, guarded by Workspace.mu
	stopping        atomic.Bool
	job             *win32.ProcessJob
	// One writer at a time: the encoder is not safe for concurrent use, and
	// bound methods, the UI and media requests all write to the pipe.
	writeMu sync.Mutex
	// pending holds the replies awaited by request, by request ID.
	pending sync.Map
}

// expect registers the channel that receives the reply to id.
func (p *profileProcess) expect(id string) chan profile.Message {
	ch := make(chan profile.Message, 1)
	p.pending.Store(id, ch)
	return ch
}

func (p *profileProcess) forget(id string) { p.pending.Delete(id) }

// replyTo returns the channel waiting for the reply to id, if any.
func (p *profileProcess) replyTo(id string) (chan profile.Message, bool) {
	value, ok := p.pending.Load(id)
	if !ok {
		return nil, false
	}
	ch, ok := value.(chan profile.Message)
	return ch, ok
}

type Workspace struct {
	mu               sync.Mutex
	data             State
	file             string
	theme            string
	window           *mygo.Window
	processes        map[string]*profileProcess
	bounds           Bounds
	closing          atomic.Bool
	selectionWake    chan struct{} // non-nil once background startup has been queued
	tray             *trayState
	notifications    sync.Map
	notifyMu         sync.Mutex
	notifyWarned     atomic.Bool
	notifyRetryDelay time.Duration
	showNotify       func(mygo.NotificationOptions, func()) (*mygo.Notification, error)
	deletedIDs       []string
	previewMu        sync.Mutex
	// dlMu guards the downloads of every profile, which the profile readers
	// update without waiting for mu.
	dlMu               sync.Mutex
	downloadItems      map[string]DownloadItem
	downloadDirs       map[string]string
	downloadPrompts    map[string]DownloadPrompt
	userscripts        *userscriptStore
	sounds             map[string]*notificationSoundStore
	updater            *updaterState
	features           FeatureSettings
	waiting            map[string][]string
	featuresFile       string
	safeMode           bool
	shortcutRegistered string
	crashMu            sync.Mutex
	crashMarker        string
	crashRecovered     bool
	lastUsed           map[string]time.Time
}

// idleVictims lists running profiles that are not active and have been idle
// longer than threshold.
func idleVictims(now time.Time, active string, lastUsed map[string]time.Time, running map[string]*profileProcess, threshold time.Duration) []string {
	var victims []string
	for id := range running {
		if id == active {
			continue
		}
		if used, ok := lastUsed[id]; ok && now.Sub(used) >= threshold {
			victims = append(victims, id)
		}
	}
	slices.Sort(victims)
	return victims
}

// watchIdleProfiles stops workers that have not been viewed for 15 minutes
// when the unloadIdle toggle is on; they start again when selected.
func (w *Workspace) watchIdleProfiles() {
	for {
		time.Sleep(time.Minute)
		if w.closing.Load() || !w.Features().UnloadIdle {
			continue
		}
		w.mu.Lock()
		victims := idleVictims(time.Now(), w.data.ActiveID, w.lastUsed, w.processes, 15*time.Minute)
		var stopped []*profileProcess
		for _, id := range victims {
			stopped = append(stopped, w.detachProfileLocked(id))
			delete(w.lastUsed, id)
		}
		w.mu.Unlock()
		for _, p := range stopped {
			w.stopProcess(p)
		}
	}
}

// crashFallbackNeeded reports whether the previous start ended before the
// first profile was ready. It is read by beginProfile for browser arguments.
func (w *Workspace) crashFallbackNeeded() bool {
	w.crashMu.Lock()
	defer w.crashMu.Unlock()
	return w.crashRecovered
}

// clearCrashMarker marks the start as healthy; a crash before the first
// profile becomes ready keeps it so the next start uses software rendering.
func (w *Workspace) clearCrashMarker() {
	w.crashMu.Lock()
	defer w.crashMu.Unlock()
	if w.crashMarker != "" {
		_ = os.Remove(w.crashMarker)
		w.crashMarker = ""
	}
	w.crashRecovered = false
}

func openWorkspace() (*Workspace, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return nil, err
	}
	tabsFile := filepath.Join(dir, "tabs.json")
	alreadyInitialized := fileExistsRegular(tabsFile)
	oldName := legacyAppName(mygo.App.Name())
	var oldUserData, oldLocalData string
	var appMigrated bool
	if !alreadyInitialized && oldName != "" {
		oldUserData = filepath.Join(filepath.Dir(dir), oldName)
		oldLocalData = legacyProfileDirectory(oldName)
		newLocalData := legacyProfileDirectory(mygo.App.Name())
		appMigrated, err = migrateAppStorage(oldUserData, dir, oldLocalData, newLocalData)
		if err != nil {
			return nil, fmt.Errorf("memigrasi data versi lama: %w", err)
		}
	}
	w := &Workspace{
		file:         tabsFile,
		processes:    make(map[string]*profileProcess),
		tray:         newTrayState(filepath.Join(dir, "dnd.json")),
		userscripts:  newUserscriptStore(filepath.Join(dir, "userscripts"), filepath.Join(dir, "userscripts.json")),
		sounds:       make(map[string]*notificationSoundStore),
		updater:      newUpdaterState(),
		featuresFile: filepath.Join(dir, "features.json"),
		safeMode:     slices.Contains(os.Args[1:], "--safe-mode"),
		crashMarker:  filepath.Join(dir, "starting.marker"),
		lastUsed:     make(map[string]time.Time),
		waiting:      make(map[string][]string),
	}
	if _, err := os.Stat(w.crashMarker); err == nil {
		w.crashRecovered = true
	} else {
		_ = os.WriteFile(w.crashMarker, []byte("1"), 0o600)
	}
	if data, err := os.ReadFile(w.featuresFile); err == nil {
		var raw map[string]json.RawMessage
		err := json.Unmarshal(data, &raw)
		if err == nil {
			err = json.Unmarshal(data, &w.features)
		}
		if err != nil {
			log.Printf("features.json tidak valid: %v", err)
			w.features = FeatureSettings{}
		} else if hasLegacyFeatureToggles(raw) {
			if err := w.userscripts.migrateFeatures(data); err != nil {
				log.Printf("migrasi fitur userscript lama: %v", err)
			} else {
				for _, key := range legacyFeatureToggleKeys {
					delete(raw, key)
				}
				migrated, err := json.MarshalIndent(raw, "", "  ")
				if err == nil {
					err = writeFileAtomic(w.featuresFile, migrated)
				}
				if err != nil {
					log.Printf("menyimpan features.json setelah migrasi: %v", err)
				}
			}
		}
	}
	if err := w.loadDND(); err != nil {
		// A broken dnd.json must not keep the app from starting: the defaults
		// are used and the user is told.
		w.tray.loadErr = err
	}
	data, err := os.ReadFile(w.file)
	if errors.Is(err, os.ErrNotExist) {
		w.data = State{Tabs: []Tab{newTab("WhatsApp 1")}}
		w.data.ActiveID = w.data.Tabs[0].ID
		w.sounds[w.data.ActiveID] = newNotificationSoundStore(w.profileDir(w.data.ActiveID))
		if err := w.save(w.data); err != nil {
			return nil, err
		}
		if oldName != "" {
			if exePath, exeErr := os.Executable(); exeErr == nil {
				maybeUninstallLegacyApp(exePath, appMigrated, oldUserData, dir, oldLocalData, readWindowsUninstallEntry, runSilentUninstaller)
			}
		}
		return w, nil
	}
	if err != nil {
		return nil, err
	}
	var stored storedState
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("tabs.json tidak valid: %w", err)
	}
	w.data, w.deletedIDs = stored.State, stored.DeletedIDs
	// Counts are runtime state; a stored one is stale the moment the app quit.
	for i := range w.data.Tabs {
		w.data.Tabs[i].Unread = 0
	}
	seen := map[string]bool{}
	for _, tab := range w.data.Tabs {
		if !profile.ValidID(tab.ID) || seen[tab.ID] {
			return nil, errors.New("ID profil dalam tabs.json tidak valid/duplikat")
		}
		if _, err := cleanName(tab.Name); err != nil {
			return nil, err
		}
		seen[tab.ID] = true
	}
	if len(w.data.Tabs) == 0 {
		w.data.Tabs = []Tab{}
		w.data.ActiveID = ""
	} else if !seen[w.data.ActiveID] {
		return nil, errors.New("tab aktif dalam tabs.json tidak ditemukan")
	}
	for _, id := range w.deletedIDs {
		if !profile.ValidID(id) || seen[id] {
			return nil, errors.New("antrean penghapusan profil tidak valid")
		}
		seen[id] = true
	}
	// Move each live profile's legacy data into the canonical root before any
	// of its workers can start. Deleted profiles are cleaned, not migrated.
	for _, tab := range w.data.Tabs {
		if err := w.migrateProfile(tab.ID); err != nil {
			return nil, err
		}
		w.sounds[tab.ID] = newNotificationSoundStore(w.profileDir(tab.ID))
	}
	if err := w.migrateNotificationSounds(dir); err != nil {
		log.Printf("migrasi suara profil: %v", err)
	}
	if !alreadyInitialized && oldName != "" {
		if exePath, exeErr := os.Executable(); exeErr == nil {
			maybeUninstallLegacyApp(exePath, appMigrated, oldUserData, dir, oldLocalData, readWindowsUninstallEntry, runSilentUninstaller)
		}
	}
	return w, nil
}

func newTab(name string) Tab {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		panic(err)
	}
	return Tab{ID: hex.EncodeToString(id[:]), Name: name}
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsAny(name, "\r\n\x00") {
		return "", errors.New("nama tab harus 1–60 karakter tanpa baris baru")
	}
	return name, nil
}

func cleanIcon(icon string) (string, error) {
	icon = strings.TrimSpace(strings.ToLower(icon))
	if len(icon) > 40 {
		return "", errors.New("nama ikon profil terlalu panjang")
	}
	for _, r := range icon {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-') {
			return "", errors.New("nama ikon profil tidak valid")
		}
	}
	return icon, nil
}

func (w *Workspace) save(state State) error {
	data, err := json.MarshalIndent(storedState{State: state, DeletedIDs: w.deletedIDs}, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(w.file, data)
}

// writeFileAtomic replaces a settings file in one step: a crash mid-write
// leaves the old file, never a truncated one.
func writeFileAtomic(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (w *Workspace) snapshot() State {
	state := State{Tabs: slices.Clone(w.data.Tabs), ActiveID: w.data.ActiveID}
	for _, tab := range w.data.Tabs {
		for _, chat := range w.waiting[tab.ID] {
			state.Waiting = append(state.Waiting, WaitingItem{ProfileID: tab.ID, Profile: tab.Name, Chat: chat})
		}
	}
	return state
}
func (w *Workspace) index(id string) int {
	return slices.IndexFunc(w.data.Tabs, func(t Tab) bool { return t.ID == id })
}

func (w *Workspace) State() (State, error) {
	w.mu.Lock()
	id := w.data.ActiveID
	var initial *State
	if len(w.data.Tabs) > 1 && w.selectionWake == nil {
		w.selectionWake = make(chan struct{}, 1)
		snapshot := w.snapshot()
		initial = &snapshot
	}
	w.mu.Unlock()
	var startErr error
	if id != "" {
		startErr = w.start(id)
	}
	w.mu.Lock()
	state := w.snapshot()
	w.mu.Unlock()
	w.place()
	if initial != nil {
		go w.startBackgroundProfiles(*initial)
	}
	if startErr != nil && w.window != nil && !w.closing.Load() {
		// Report the boot failure without hiding the saved tabs: a rejected
		// State() would make the shell look as if every profile disappeared.
		WorkerError.Emit(w.window, fmt.Sprintf("Profil aktif gagal dibuka: %v", startErr))
	}
	return state, nil
}

// setSelection updates the selected tab and wakes background startup, if any.
// The caller holds w.mu.
func (w *Workspace) setSelection(state State) {
	w.data = state
	select {
	case w.selectionWake <- struct{}{}:
	default:
	}
}

// waitForForeground releases w.mu only while waiting and rechecks the current
// selection under the lock before permitting another worker to start.
func (w *Workspace) waitForForeground() {
	for !w.closing.Load() {
		active := w.processes[w.data.ActiveID]
		if active == nil {
			return
		}
		// Give the chat list a head start, but don't hold notifications from
		// other accounts indefinitely if this tab is signed out or slow.
		remaining := time.Until(active.foregroundUntil)
		if remaining <= 0 {
			return
		}
		select {
		case <-active.chatReady:
			return
		case <-active.done:
			return
		default:
		}
		wake := w.selectionWake
		w.mu.Unlock()
		timer := time.NewTimer(remaining)
		select {
		case <-active.chatReady:
		case <-active.done:
		case <-wake:
		case <-timer.C:
		}
		timer.Stop()
		w.mu.Lock()
	}
}

func (w *Workspace) startBackgroundProfiles(initial State) {
	for _, tab := range initial.Tabs {
		if tab.ID == initial.ActiveID {
			continue
		}
		w.mu.Lock()
		w.waitForForeground()
		if w.closing.Load() {
			w.mu.Unlock()
			return
		}
		if tab.ID == w.data.ActiveID || w.index(tab.ID) < 0 {
			w.mu.Unlock()
			continue
		}
		p, err := w.beginProfile(tab.ID)
		wait := err == nil && p.hwnd == 0
		w.mu.Unlock()
		if wait {
			hwnd, readyErr := p.waitReady()
			w.mu.Lock()
			current := w.processes[tab.ID] == p && !w.closing.Load()
			w.mu.Unlock()
			if current {
				err = w.finishProfile(tab.ID, p, hwnd, readyErr)
				if err == nil {
					w.place()
				}
			} else {
				continue
			}
		}
		if err != nil && w.window != nil && !w.closing.Load() {
			WorkerError.Emit(w.window, fmt.Sprintf("Profil %q gagal dimulai: %v", tab.Name, err))
		}
	}
}

// RouteActiveURL loads a web.whatsapp.com URL in the active profile page.
func (w *Workspace) RouteActiveURL(link string) error {
	if !strings.HasPrefix(link, "https://web.whatsapp.com/") {
		return errors.New("tautan WhatsApp tidak valid")
	}
	w.mu.Lock()
	p := w.processes[w.data.ActiveID]
	w.mu.Unlock()
	if p == nil {
		return errors.New("profil aktif belum berjalan")
	}
	return w.sendCommand(p, profile.Command{Action: "navigate", URL: link})
}

// OpenExternalURL opens an http/https link in the user's default browser.
func (w *Workspace) OpenExternalURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return errors.New("tautan eksternal tidak valid")
	}
	return mygo.Shell.OpenExternal(profile.StripTrackingParams(parsed.String()))
}

func hasLegacyFeatureToggles(raw map[string]json.RawMessage) bool {
	for _, key := range legacyFeatureToggleKeys {
		if _, ok := raw[key]; ok {
			return true
		}
	}
	return false
}

// documentStartKey identifies the enabled document-start script set baked into
// a worker's preload. Other lifecycle stages reload from the pushed list.
func documentStartKey(payloads []profile.UserscriptPayload) string {
	var key strings.Builder
	for _, script := range payloads {
		if profile.NormalizeRunAt(script.RunAt) != profile.RunAtDocumentStart {
			continue
		}
		hash := script.Hash
		if hash == "" {
			hash = profile.HashUserscript(script.Code)
		}
		key.WriteString(script.ID)
		key.WriteByte(':')
		key.WriteString(hash)
		key.WriteByte('\n')
	}
	return key.String()
}

func (p *profileProcess) documentStartReloadNeeded() bool {
	return p.docStartLoaded != p.docStartLatest
}

// featureCommand builds the profile command that carries the native download
// sorting toggles.
func featureCommand(f FeatureSettings) profile.Command {
	return profile.Command{
		Action:        "features",
		SortDownloads: f.SortDownloads,
		SortChats:     f.SortChatDownloads,
	}
}

// Features returns the saved feature toggles.
func (w *Workspace) Features() FeatureSettings {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.features
}

// SetFeatures saves the feature toggles and pushes them to every running
// profile.
func (w *Workspace) SetFeatures(next FeatureSettings) error {
	next.ShowShortcut = strings.TrimSpace(next.ShowShortcut)
	next.Proxy = strings.TrimSpace(next.Proxy)
	if next.Proxy != "" && !validProxy(next.Proxy) {
		return errors.New("proxy harus berbentuk host:port atau http://host:port / socks5://host:port")
	}
	w.mu.Lock()
	previous := w.features
	w.features = next
	file := w.featuresFile
	w.mu.Unlock()
	data, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = writeFileAtomic(file, data)
	}
	if err != nil {
		w.mu.Lock()
		w.features = previous
		w.mu.Unlock()
		return err
	}
	cmd := featureCommand(next)
	w.mu.Lock()
	if w.safeMode {
		cmd = featureCommand(FeatureSettings{})
	}
	procs := make([]*profileProcess, 0, len(w.processes))
	for _, p := range w.processes {
		procs = append(procs, p)
	}
	w.mu.Unlock()
	for _, p := range procs {
		_ = w.sendCommand(p, cmd)
	}
	w.applyGlobalShortcut()
	return nil
}

// applyGlobalShortcut registers or replaces the show-window shortcut. It is
// called from WhenReady at startup and from SetFeatures afterwards; calls
// before the app is ready are ignored because Register panics on main then
// (WhenReady registers the saved value once it fires).
func (w *Workspace) applyGlobalShortcut() {
	if !mygo.App.IsReady() {
		return
	}
	w.mu.Lock()
	acc := w.features.ShowShortcut
	previous := w.shortcutRegistered
	safe := w.safeMode
	w.mu.Unlock()
	if safe {
		acc = ""
	}
	if acc == previous {
		return
	}
	if previous != "" {
		mygo.GlobalShortcut.Unregister(previous)
	}
	w.mu.Lock()
	w.shortcutRegistered = ""
	w.mu.Unlock()
	if acc == "" {
		return
	}
	if err := mygo.GlobalShortcut.Register(acc, w.showWindow); err != nil {
		if w.window != nil && !w.window.IsDestroyed() {
			WorkerError.Emit(w.window, "Shortcut global tidak dapat didaftarkan: "+err.Error())
		}
		return
	}
	w.mu.Lock()
	w.shortcutRegistered = acc
	w.mu.Unlock()
}

// SetTheme applies the workspace theme to all WhatsApp profiles.
func (w *Workspace) SetTheme(theme string) error {
	if theme != profile.ThemeSystem && theme != profile.ThemeLight && theme != profile.ThemeDark {
		return errors.New("tema tidak valid")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.theme = theme
	var errs []error
	for id, p := range w.processes {
		if i := w.index(id); i >= 0 && w.data.Tabs[i].Theme != "" {
			continue
		}
		if err := w.sendCommand(p, profile.Command{Action: "theme", Theme: theme}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SetProfileTheme sets or clears one profile's WhatsApp theme override and
// applies it immediately to the running profile.
func (w *Workspace) SetProfileTheme(id, theme string) (State, error) {
	if theme != "" && theme != profile.ThemeLight && theme != profile.ThemeDark {
		return State{}, errors.New("tema profil harus light atau dark")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	i := w.index(id)
	if i < 0 {
		return State{}, errors.New("tab tidak ditemukan")
	}
	w.data.Tabs[i].Theme = theme
	if err := w.save(w.data); err != nil {
		return State{}, err
	}
	effective := theme
	if effective == "" {
		effective = w.theme
	}
	if effective == "" {
		effective = profile.ThemeSystem
	}
	if p := w.processes[id]; p != nil {
		if err := w.sendCommand(p, profile.Command{Action: "theme", Theme: effective}); err != nil {
			return w.snapshot(), err
		}
	}
	return w.snapshot(), nil
}

func (w *Workspace) Create(name string) (State, error) {
	name, err := cleanName(name)
	if err != nil {
		return State{}, err
	}
	w.mu.Lock()
	if w.closing.Load() {
		w.mu.Unlock()
		return State{}, errors.New("aplikasi sedang ditutup")
	}
	tab := newTab(name)
	w.sounds[tab.ID] = newNotificationSoundStore(w.profileDir(tab.ID))
	w.mu.Unlock()
	if err := w.start(tab.ID); err != nil {
		w.mu.Lock()
		delete(w.sounds, tab.ID)
		w.mu.Unlock()
		return State{}, err
	}
	w.mu.Lock()
	if w.closing.Load() {
		p := w.detachProfileLocked(tab.ID)
		delete(w.sounds, tab.ID)
		w.mu.Unlock()
		if p != nil {
			w.stopProcess(p)
		}
		return State{}, errors.New("aplikasi sedang ditutup")
	}
	state := w.snapshot()
	state.Tabs = append(state.Tabs, tab)
	state.ActiveID = tab.ID
	err = w.save(state)
	var orphan *profileProcess
	if err != nil {
		orphan = w.detachProfileLocked(tab.ID)
		delete(w.sounds, tab.ID)
	} else {
		w.setSelection(state)
	}
	result := w.snapshot()
	w.mu.Unlock()
	if orphan != nil {
		w.stopProcess(orphan)
	}
	if err != nil {
		return State{}, err
	}
	w.place()
	return result, nil
}

func (w *Workspace) Rename(id, name string) (State, error) {
	name, err := cleanName(name)
	if err != nil {
		return State{}, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	i := w.index(id)
	if i < 0 {
		return State{}, errors.New("tab tidak ditemukan")
	}
	state := w.snapshot()
	state.Tabs[i].Name = name
	if err := w.save(state); err != nil {
		return State{}, err
	}
	w.data = state
	return w.snapshot(), nil
}

// SetIcon updates and persists the custom icon key for a profile tab.
func (w *Workspace) SetIcon(id, icon string) (State, error) {
	icon, err := cleanIcon(icon)
	if err != nil {
		return State{}, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	i := w.index(id)
	if i < 0 {
		return State{}, errors.New("tab tidak ditemukan")
	}
	state := w.snapshot()
	state.Tabs[i].Icon = icon
	if err := w.save(state); err != nil {
		return State{}, err
	}
	w.data = state
	return w.snapshot(), nil
}

func (w *Workspace) Activate(id string) (State, error) {
	w.mu.Lock()
	if w.index(id) < 0 {
		w.mu.Unlock()
		return State{}, errors.New("tab tidak ditemukan")
	}
	w.mu.Unlock()
	if err := w.start(id); err != nil {
		return State{}, err
	}
	w.mu.Lock()
	if w.index(id) < 0 {
		w.mu.Unlock()
		return State{}, errors.New("tab tidak ditemukan")
	}
	if w.lastUsed != nil {
		w.lastUsed[id] = time.Now()
	}
	state := w.snapshot()
	state.ActiveID = id
	if err := w.save(state); err != nil {
		w.mu.Unlock()
		return State{}, err
	}
	w.setSelection(state)
	result := w.snapshot()
	w.mu.Unlock()
	w.place()
	return result, nil
}

func (w *Workspace) Remove(id string) (State, error) {
	w.mu.Lock()
	i := w.index(id)
	if i < 0 {
		w.mu.Unlock()
		return State{}, errors.New("tab tidak ditemukan")
	}
	state := w.snapshot()
	wasActive := state.ActiveID == id
	removed := state.Tabs[i].Unread
	state.Tabs = append(state.Tabs[:i:i], state.Tabs[i+1:]...)
	if wasActive {
		state.ActiveID = ""
		if len(state.Tabs) > 0 {
			state.ActiveID = state.Tabs[min(i, len(state.Tabs)-1)].ID
		}
	}
	// Persist deletion intent before touching login data. A locked cache may be
	// cleaned later, but must never resurrect the tab or lose its deletion request.
	previous := w.deletedIDs
	w.deletedIDs = append(slices.Clone(previous), id)
	if err := w.save(state); err != nil {
		w.deletedIDs = previous
		w.mu.Unlock()
		return State{}, err
	}
	w.setSelection(state)
	stopped := w.detachProfileLocked(id)
	delete(w.sounds, id)
	var closing []*mygo.Notification
	w.notifications.Range(func(key, value any) bool {
		if strings.HasPrefix(key.(string), id+"/") {
			closing = append(closing, value.(*mygo.Notification))
			w.notifications.Delete(key)
		}
		return true
	})
	replacement := ""
	if wasActive && state.ActiveID != "" && w.window != nil {
		replacement = state.ActiveID
	}
	w.mu.Unlock()
	// Tray refresh and notification closes block on the UI thread; never call
	// them while holding w.mu.
	if removed > 0 {
		w.addUnread(-removed)
	}
	for _, n := range closing {
		n.Close()
	}
	if stopped != nil {
		w.stopProcess(stopped)
	}
	if replacement != "" {
		if err := w.start(replacement); err != nil && w.window != nil {
			WorkerError.Emit(w.window, fmt.Sprintf("Tab dihapus; profil pengganti gagal dimulai: %v", err))
		}
	}
	if err := w.cleanupDeleted(); err != nil && w.window != nil {
		WorkerError.Emit(w.window, "Tab dihapus; pembersihan data tertunda dan akan dicoba saat aplikasi dibuka: "+err.Error())
	}
	w.mu.Lock()
	state = w.snapshot()
	w.mu.Unlock()
	w.place()
	return state, nil
}

func (w *Workspace) Resize(bounds Bounds) error {
	for _, n := range []float64{bounds.X, bounds.Y, bounds.Width, bounds.Height, bounds.Scale} {
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 32768 {
			return errors.New("ukuran viewport tidak valid")
		}
	}
	if bounds.Scale < 0.25 || bounds.Scale > 8 {
		return errors.New("skala viewport tidak valid")
	}
	w.mu.Lock()
	w.bounds = bounds
	w.mu.Unlock()
	w.place()
	return nil
}

func (w *Workspace) Reload() error {
	w.mu.Lock()
	id := w.data.ActiveID
	w.mu.Unlock()
	if id == "" {
		return errors.New("tidak ada tab aktif")
	}
	if err := w.start(id); err != nil {
		return err
	}
	w.mu.Lock()
	p := w.processes[id]
	needsRestart := p != nil && p.documentStartReloadNeeded()
	w.mu.Unlock()
	if p == nil {
		return errors.New("profil aktif belum berjalan")
	}
	if needsRestart {
		w.stop(id)
		if err := w.start(id); err != nil {
			return err
		}
		w.place()
		return nil
	}
	w.place()
	return w.send(p, "reload")
}

// ClearCache clears the downloaded web content of the active profile only.
// Cookies, local storage and IndexedDB are kept, so the tab reopens signed in.
func (w *Workspace) ClearCache() error {
	w.mu.Lock()
	if w.closing.Load() {
		w.mu.Unlock()
		return errors.New("aplikasi sedang ditutup")
	}
	id := w.data.ActiveID
	if id == "" {
		w.mu.Unlock()
		return errors.New("tidak ada tab aktif")
	}
	dir := w.profileDir(id)
	stopped := w.detachProfileLocked(id)
	w.mu.Unlock()
	// WebView2 maps its cache files, so they are cleared with the worker down.
	if stopped != nil {
		w.stopProcess(stopped)
	}
	err := clearProfileCache(dir, profileName(id))
	if startErr := w.start(id); startErr != nil {
		return errors.Join(err, startErr)
	}
	w.place()
	return err
}

// OpenDevTools opens the web inspector of the active profile, also in builds
// made for release.
func (w *Workspace) OpenDevTools() error {
	w.mu.Lock()
	id := w.data.ActiveID
	w.mu.Unlock()
	if id == "" {
		return errors.New("tidak ada tab aktif")
	}
	if err := w.start(id); err != nil {
		return err
	}
	w.mu.Lock()
	p := w.processes[id]
	w.mu.Unlock()
	if p == nil {
		return errors.New("profil aktif belum berjalan")
	}
	return w.send(p, "devtools")
}

// MediaSettings is the microphone and camera choice of the active profile,
// with the devices its own WebView2 reports.
type MediaSettings struct {
	Audio   []MediaDevice `json:"audio"`
	Video   []MediaDevice `json:"video"`
	AudioID string        `json:"audioId"`
	VideoID string        `json:"videoId"`
}

// MediaDevice is a microphone or camera of the profile.
type MediaDevice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// MediaDevices lists the microphones and cameras of the active profile and the
// device it has chosen. The list comes from the profile's WebView2 page, which
// is the only place the real devices exist.
func (w *Workspace) MediaDevices() (MediaSettings, error) {
	p, err := w.activeProcess()
	if err != nil {
		return MediaSettings{}, err
	}
	msg, err := w.request(p, profile.Command{Action: "media"})
	if err != nil {
		return MediaSettings{}, err
	}
	devices := func(list []profile.MediaDevice) []MediaDevice {
		out := make([]MediaDevice, 0, len(list))
		for _, d := range list {
			out = append(out, MediaDevice{ID: d.ID, Label: d.Label})
		}
		return out
	}
	return MediaSettings{
		Audio: devices(msg.Audio), Video: devices(msg.Video),
		AudioID: msg.AudioID, VideoID: msg.VideoID,
	}, nil
}

// SetMediaDevices chooses the microphone and camera of the active profile.
// Empty IDs mean the system default. The choice is stored in the profile, so
// every call it makes, popups included, uses it.
func (w *Workspace) SetMediaDevices(audioID, videoID string) error {
	if len(audioID) > 256 || len(videoID) > 256 {
		return errors.New("ID perangkat tidak valid")
	}
	p, err := w.activeProcess()
	if err != nil {
		return err
	}
	_, err = w.request(p, profile.Command{Action: "setmedia", AudioID: audioID, VideoID: videoID})
	return err
}

// Snapshot returns a JPEG data URL of the active profile's page. The profile
// runs in a child window that the shell hides behind a dialog, so the dialog
// needs this still to show the page instead of an empty background. It returns
// "" when no profile runs, without starting one.
func (w *Workspace) Snapshot() (string, error) {
	w.mu.Lock()
	p := w.processes[w.data.ActiveID]
	w.mu.Unlock()
	if p == nil {
		return "", nil
	}
	msg, err := w.request(p, profile.Command{Action: "snapshot"})
	if err != nil {
		return "", err
	}
	if len(msg.Image) == 0 {
		return "", errors.New("tangkapan layar profil kosong")
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(msg.Image), nil
}

// activeProcess returns the worker of the active tab, starting it if needed.
func (w *Workspace) activeProcess() (*profileProcess, error) {
	w.mu.Lock()
	if w.closing.Load() {
		w.mu.Unlock()
		return nil, errors.New("aplikasi sedang ditutup")
	}
	id := w.data.ActiveID
	w.mu.Unlock()
	if id == "" {
		return nil, errors.New("tidak ada tab aktif")
	}
	if err := w.start(id); err != nil {
		return nil, err
	}
	w.mu.Lock()
	p := w.processes[id]
	w.mu.Unlock()
	if p == nil {
		return nil, errors.New("profil aktif tidak berjalan")
	}
	return p, nil
}

// request sends a command and waits for the reply with its ID. The worker
// answers with Message.Err set when it fails.
func (w *Workspace) request(p *profileProcess, cmd profile.Command) (profile.Message, error) {
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return profile.Message{}, err
	}
	cmd.ID = hex.EncodeToString(id[:])
	reply := p.expect(cmd.ID)
	defer p.forget(cmd.ID)
	if err := w.sendCommand(p, cmd); err != nil {
		return profile.Message{}, fmt.Errorf("mengirim permintaan ke profil: %w", err)
	}
	select {
	case msg := <-reply:
		if msg.Err != "" {
			return msg, errors.New(msg.Err)
		}
		return msg, nil
	case <-p.done:
		return profile.Message{}, errors.New("profil berhenti sebelum menjawab")
	case <-time.After(20 * time.Second):
		return profile.Message{}, errors.New("profil tidak menjawab permintaan")
	}
}

func profileName(id string) string { return mygo.App.Name() + "-profile-" + id }

// start reserves under w.mu, but never holds it while waiting for the worker.
func (w *Workspace) start(id string) error {
	w.mu.Lock()
	p, err := w.beginProfile(id)
	attached := err == nil && p.hwnd != 0
	w.mu.Unlock()
	if err != nil {
		return err
	}
	if attached {
		w.place()
		return nil
	}
	hwnd, err := p.waitReady()
	return w.finishProfile(id, p, hwnd, err)
}

// beginProfile reserves the worker under w.mu before anyone waits for its HWND.
func (w *Workspace) beginProfile(id string) (*profileProcess, error) {
	if w.closing.Load() {
		return nil, errors.New("aplikasi sedang ditutup")
	}
	if p := w.processes[id]; p != nil {
		select {
		case <-p.done:
		default:
			return p, nil
		}
		p.stopping.Store(true)
		delete(w.processes, id)
		// p.done is already closed here, so this drains the job without waiting.
		w.stopProcess(p)
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "--profile", profileName(id))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stderr = os.Stderr
	// Keep background WhatsApp audio enabled; do not inherit the shell's debugging port.
	// The profile root routes WebView2, downloads and settings under profiles/<id>;
	// the worker's --profile name stays stable for single-instance identity.
	root := w.profileDir(id)
	features := w.features
	if w.safeMode {
		features = FeatureSettings{}
	}
	args := browserArguments(features)
	if w.crashFallbackNeeded() {
		args += " --disable-gpu"
	}
	cmd.Env = append(os.Environ(),
		"WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS="+args,
		profile.EnvProfileData+"="+root,
	)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		out.Close()
		return nil, err
	}
	p := &profileProcess{
		cmd: cmd, input: input, done: make(chan struct{}), chatReady: make(chan struct{}),
		ready: make(chan struct{}), deadline: time.Now().Add(30 * time.Second),
	}
	job, err := win32.ContainProcess(cmd.Process.Pid)
	if err != nil {
		input.Close()
		cmd.Process.Kill()
		cmd.Wait()
		out.Close()
		return nil, fmt.Errorf("mengisolasi proses profil: %w", err)
	}
	p.job = job
	payloads, _ := w.activeUserscriptPayloads()
	var soundPayload *profile.NotificationSoundsPayload
	if store := w.sounds[id]; store != nil {
		sp := store.payload()
		soundPayload = &sp
	}
	theme := w.theme
	if i := w.index(id); i >= 0 && w.data.Tabs[i].Theme != "" {
		theme = w.data.Tabs[i].Theme
	}
	if w.safeMode {
		theme = profile.ThemeSystem
		payloads = nil
	}
	p.docStartLoaded = documentStartKey(payloads)
	p.docStartLatest = p.docStartLoaded
	startCommand := featureCommand(features)
	startCommand.Action = "start"
	startCommand.Theme = theme
	startCommand.Userscripts = payloads
	startCommand.Sounds = soundPayload
	startCommand.SafeMode = w.safeMode
	if err := w.sendCommand(p, startCommand); err != nil {
		job.Close()
		input.Close()
		cmd.Wait()
		out.Close()
		return nil, err
	}
	w.processes[id] = p
	if w.lastUsed != nil {
		w.lastUsed[id] = time.Now()
	}
	updates := make(chan profileStatus, 1)
	go func() {
		for status := range updates {
			w.applyProfileStatus(id, p, status)
		}
	}()
	go func() {
		defer close(updates)
		var status profileStatus
		scanner := bufio.NewScanner(out)
		// Dialog backdrops and photo notifications exceed the default 64 KiB
		// token limit the profile side already allows.
		scanner.Buffer(make([]byte, 0, 64*1024), profile.MaxLineBytes)
		for scanner.Scan() {
			var msg profile.Message
			if json.Unmarshal(scanner.Bytes(), &msg) != nil {
				continue
			}
			switch msg.Kind {
			case "ready":
				select {
				case <-p.ready:
				default:
					p.readyHWND = msg.HWND
					close(p.ready)
				}
			case "notify":
				go func(m profile.Message) {
					if err := w.notify(id, m); err != nil {
						if w.window != nil && !w.window.IsDestroyed() && !w.closing.Load() {
							WorkerError.Emit(w.window, err.Error())
						}
					}
				}(msg)
			case "unread":
				// The preload only reports unread counts once the chat list exists.
				// WebView navigation completion alone doesn't mean WhatsApp is usable.
				select {
				case <-p.chatReady:
				default:
					close(p.chatReady)
				}
				status.unread = msg.Count
				status.publish(updates)
			case "waiting":
				status.waiting = msg.Waiting[:min(100, len(msg.Waiting))]
				status.publish(updates)
			case "error":
				WorkerError.Emit(w.window, msg.Body)
			case "external":
				if strings.HasPrefix(msg.URL, "https://") || strings.HasPrefix(msg.URL, "http://") {
					if err := mygo.Shell.OpenExternal(profile.StripTrackingParams(msg.URL)); err != nil {
						WorkerError.Emit(w.window, err.Error())
					}
				}
			case "media":
				if ch, ok := p.replyTo(msg.ID); ok {
					select {
					case ch <- msg:
					default:
					}
				}
			case "download":
				if msg.Download != nil {
					w.mergeDownload(id, *msg.Download, msg.Dir)
				}
			case "download_ask":
				if msg.Prompt != nil {
					go w.queueDownloadPrompt(id, p, *msg.Prompt)
				}
			case "downloads":
				if msg.ID != "" {
					// The reply to a folder change.
					if ch, ok := p.replyTo(msg.ID); ok {
						select {
						case ch <- msg:
						default:
						}
					}
					continue
				}
				w.mergeDownloads(id, msg)
			case "snapshot":
				if ch, ok := p.replyTo(msg.ID); ok {
					select {
					case ch <- msg:
					default:
					}
				}
			case "dismiss":
				if n, ok := w.notifications.LoadAndDelete(id + "/" + msg.Token); ok {
					n.(*mygo.Notification).Close()
				}
			}
		}
		// A token over MaxLineBytes ends the loop without a message about it,
		// and the tab would look as if it simply stopped.
		scanErr := scanner.Err()
		if scanErr != nil {
			// Can't drain further output. The worker could be blocked writing it.
			_ = cmd.Process.Kill()
		}
		cmd.Wait()
		w.clearDownloadPrompts(id)
		close(p.done)
		if !w.closing.Load() && !p.stopping.Load() {
			profileStatus{}.publish(updates)
			if scanErr != nil {
				WorkerError.Emit(w.window, "Kanal profil terputus: "+scanErr.Error()+". Pilih tab atau Muat ulang untuk membukanya kembali.")
			} else {
				WorkerError.Emit(w.window, "Proses tab berhenti. Pilih tab atau Muat ulang untuk membukanya kembali.")
			}
		}
	}()
	return p, nil
}

func (p *profileProcess) waitReady() (uintptr, error) {
	timer := time.NewTimer(time.Until(p.deadline))
	defer timer.Stop()
	select {
	case <-p.ready:
		return p.readyHWND, nil
	case <-p.done:
		return 0, errors.New("proses profil gagal dimulai")
	case <-timer.C:
		return 0, errors.New("waktu memulai profil habis")
	}
}

// finishProfile attaches the worker once without holding w.mu across the
// main-thread call. A worker detached while waiting for the window is ignored.
func (w *Workspace) finishProfile(id string, p *profileProcess, hwnd uintptr, readyErr error) error {
	p.attachMu.Lock()
	defer p.attachMu.Unlock()

	w.mu.Lock()
	if w.processes[id] != p || w.closing.Load() || p.hwnd != 0 {
		w.mu.Unlock()
		return nil
	}
	win := w.window
	w.mu.Unlock()

	err := readyErr
	if err == nil {
		if win == nil {
			err = errors.New("jendela workspace belum siap")
		} else {
			mygo.RunOnMain(func() { err = win32.Attach(hwnd, win.NativeHandle()) })
		}
	}
	if err == nil {
		w.mu.Lock()
		if w.processes[id] != p || w.closing.Load() {
			w.mu.Unlock()
			return nil
		}
		p.hwnd = hwnd
		p.foregroundUntil = time.Now().Add(15 * time.Second)
		if w.lastUsed != nil {
			w.lastUsed[id] = time.Now()
		}
		w.clearCrashMarker()
		w.mu.Unlock()
		w.place()
		return nil
	}
	w.mu.Lock()
	if w.processes[id] == p {
		p.stopping.Store(true)
		delete(w.processes, id)
	}
	w.mu.Unlock()
	go w.stopProcess(p)
	return err
}

func (w *Workspace) send(p *profileProcess, action string) error {
	return w.sendCommand(p, profile.Command{Action: action})
}

func (w *Workspace) sendCommand(p *profileProcess, cmd profile.Command) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	return json.NewEncoder(p.input).Encode(cmd)
}

// detachProfileLocked removes a worker from w.processes. The caller holds w.mu
// and stops it after unlocking.
func (w *Workspace) detachProfileLocked(id string) *profileProcess {
	p := w.processes[id]
	if p == nil {
		return nil
	}
	p.stopping.Store(true)
	delete(w.processes, id)
	return p
}

func (w *Workspace) stop(id string) {
	w.mu.Lock()
	p := w.detachProfileLocked(id)
	w.mu.Unlock()
	if p != nil {
		w.stopProcess(p)
	}
}

func (w *Workspace) stopProcess(p *profileProcess) {
	// EOF asks the worker to quit without waiting for another pipe write.
	if p.input != nil {
		_ = p.input.Close()
	}
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		// Terminate the entire contained tree below, not only its worker.
	}
	if p.job != nil {
		if err := p.job.Close(); err != nil {
			if p.cmd != nil && p.cmd.Process != nil {
				_ = p.cmd.Process.Kill()
			}
			if w.window != nil {
				WorkerError.Emit(w.window, err.Error())
			}
		}
	}
	if p.done != nil {
		<-p.done
	}
}

// place snapshots the target windows under w.mu, then posts placement to the
// main thread with no workspace lock held.
func (w *Workspace) place() {
	type target struct {
		hwnd   uintptr
		active bool
	}
	w.mu.Lock()
	b := w.bounds
	targets := make([]target, 0, len(w.processes))
	for id, p := range w.processes {
		if p.hwnd != 0 {
			targets = append(targets, target{p.hwnd, id == w.data.ActiveID})
		}
	}
	w.mu.Unlock()
	if len(targets) == 0 {
		return
	}
	pixel := func(n float64) int { return int(math.Round(n * b.Scale)) }
	x, y, width, height := pixel(b.X), pixel(b.Y), pixel(b.Width), pixel(b.Height)
	mygo.RunOnMain(func() {
		for _, target := range targets {
			win32.Place(target.hwnd, x, y, width, height, target.active)
		}
	})
}
func (w *Workspace) close() bool {
	if !w.closing.CompareAndSwap(false, true) {
		return false
	}
	w.clearCrashMarker()
	w.hideWindow()
	w.shutdownTray()

	w.mu.Lock()
	processes := w.processes
	w.processes = nil
	w.mu.Unlock()

	var stopping sync.WaitGroup
	for _, p := range processes {
		stopping.Go(func() { w.stopProcess(p) })
	}
	stopping.Wait()
	return true
}

func notificationContent(tabName, rawTitle, rawBody string) (title, body string) {
	rawTitle = strings.TrimSpace(rawTitle)
	if rawTitle != "" {
		title = tabName + " — " + rawTitle
	} else {
		title = tabName
	}
	if strings.TrimSpace(rawBody) == "" {
		body = "Pesan baru"
	} else {
		body = rawBody
	}
	return title, body
}

func (w *Workspace) notify(id string, msg profile.Message) error {
	if w.closing.Load() {
		return nil
	}
	w.mu.Lock()
	i := w.index(id)
	if i < 0 {
		w.mu.Unlock()
		return errors.New("tab notifikasi tidak ditemukan")
	}
	name := w.data.Tabs[i].Name
	store := w.sounds[id]
	w.mu.Unlock()
	// Do Not Disturb is the user's own choice: counts keep coming from the
	// page, only the popup and its sound are dropped.
	if w.DNDActive() {
		return nil
	}
	if !msg.Silent && store != nil {
		settings, _ := store.get()
		msg.Silent = settings.Message.Mode != profile.SoundModeDefault
	}
	if w.showNotify == nil && !mygo.NotificationsSupported() {
		return errors.New("notifikasi sistem tidak tersedia")
	}

	title, body := notificationContent(name, msg.Title, msg.Body)
	key := ""
	if msg.Token != "" {
		key = id + "/" + msg.Token
	}

	w.notifyMu.Lock()
	defer w.notifyMu.Unlock()

	attempt := func(image []byte) error {
		opts := mygo.NotificationOptions{
			ID: key, Title: title, Body: body, Silent: msg.Silent, Image: image,
		}
		onClick := func() {
			if key != "" {
				w.notifications.Delete(key)
			}
			go func() {
				state, err := w.Activate(id)
				if err != nil {
					if w.window != nil && !w.window.IsDestroyed() && !w.closing.Load() {
						WorkerError.Emit(w.window, err.Error())
					}
					return
				}
				w.mu.Lock()
				if p := w.processes[id]; p != nil && msg.Token != "" {
					if err := w.sendCommand(p, profile.Command{Action: "click", Token: msg.Token}); err != nil {
						if w.window != nil && !w.window.IsDestroyed() && !w.closing.Load() {
							WorkerError.Emit(w.window, "Gagal membuka percakapan dari notifikasi: "+err.Error())
						}
					}
				}
				w.mu.Unlock()
				if w.window != nil && !w.window.IsDestroyed() {
					w.window.Show()
					w.window.Restore()
					w.window.Focus()
					WorkspaceChanged.Emit(w.window, state)
				}
			}()
		}
		if w.showNotify != nil {
			n, err := w.showNotify(opts, onClick)
			if err == nil && key != "" && n != nil {
				w.notifications.Store(key, n)
			}
			return err
		}
		n := mygo.NewNotification(opts)
		if key != "" {
			w.notifications.Store(key, n)
		}
		n.OnClick(func() {
			n.Close()
			onClick()
		})
		if err := n.Show(); err != nil {
			if key != "" {
				w.notifications.Delete(key)
			}
			return err
		}
		return nil
	}

	err := attempt(msg.Image)
	if err != nil && len(msg.Image) > 0 {
		// Windows Shell_NotifyIconW can reject custom balloon icons; fall back to text-only.
		err = attempt(nil)
	}
	if err != nil {
		retryDelay := w.notifyRetryDelay
		if retryDelay == 0 {
			retryDelay = 150 * time.Millisecond
		}
		time.Sleep(retryDelay)
		err = attempt(nil)
	}
	if err == nil {
		w.notifyWarned.Store(false)
		return nil
	}
	log.Printf("notifikasi gagal ditampilkan: %v", err)
	if w.notifyWarned.CompareAndSwap(false, true) {
		return fmt.Errorf("notifikasi desktop tidak dapat ditampilkan (%v)", err)
	}
	return nil
}
