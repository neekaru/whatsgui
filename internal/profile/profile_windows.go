package profile

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"whatsappgui-new/internal/win32"
)

const whatsappOrigin = "https://web.whatsapp.com"

// EnvProfileData carries the profile's whole storage root from the workspace
// to its worker. The workspace alone knows the canonical path; the worker
// trusts it and stores WebView2 data, downloads and settings below it.
const EnvProfileData = "WHATSAPP_PROFILE_DATA"

// preloadScript runs in every WhatsApp page: the main window and call popups.
// Appearance, sound and sticker-volume state are seeded by preload() before
// WhatsApp boots. Sections are delimited by `// --- <script>.js ---` markers.
//
//go:embed scripts/preload.js
var preloadScript string

type worker struct {
	conn             *connection
	page             *mygo.Page
	pagesMu          sync.Mutex
	pages            map[*mygo.Page]struct{}
	ctx              context.Context
	downloads        *downloadManager
	pendingDownloads sync.Map
	mainReady        atomic.Bool
	themeMu          sync.Mutex
	theme            string
	soundsMu         sync.Mutex
	sounds           NotificationSoundsPayload
	userscriptsMu    sync.Mutex
	userscripts      []UserscriptPayload
	gm               *gmStorage
	name             string
	retryMu          sync.Mutex
	retryTimer       *time.Timer
	retryCount       int
	featuresMu       sync.Mutex
	features         pageFeatures
	activeChat       atomic.Value
	waitingMu        sync.Mutex
	waiting          map[string]bool
}

// pageFeatures are the optional behaviours pushed into the page preload.
type pageFeatures struct {
	UndoSend        bool `json:"undoSend"`
	PrivacyBlur     bool `json:"privacyBlur"`
	FocusMode       bool `json:"focusMode"`
	HideMutedStatus bool `json:"hideMutedStatus"`
	CompactChatList bool `json:"compactChatList"`
	WebRTCShield    bool `json:"webRTCShield"`
	SafeMode        bool `json:"safeMode"`
}

func featuresFromCommand(cmd Command) pageFeatures {
	return pageFeatures{
		UndoSend:        cmd.UndoSend,
		PrivacyBlur:     cmd.PrivacyBlur,
		FocusMode:       cmd.FocusMode,
		HideMutedStatus: cmd.HideMutedStatus,
		CompactChatList: cmd.CompactChatList,
		WebRTCShield:    cmd.WebRTCShield,
		SafeMode:        cmd.SafeMode,
	}
}

// reloadDelay is how long to wait before reloading a page that failed to load:
// 5, 10, 20, 40 seconds, then 60 seconds for as long as it keeps failing.
func reloadDelay(failures int) time.Duration {
	switch failures {
	case 0, 1:
		return 5 * time.Second
	case 2:
		return 10 * time.Second
	case 3:
		return 20 * time.Second
	case 4:
		return 40 * time.Second
	default:
		return 60 * time.Second
	}
}

// mediaList is what the injected script enumerates: microphones and cameras.
type mediaList struct {
	Audio   []MediaDevice `json:"audio"`
	Video   []MediaDevice `json:"video"`
	AudioID string        `json:"audioId"`
	VideoID string        `json:"videoId"`
}

func Run(name string) error {
	_, id, ok := strings.Cut(name, "-profile-")
	if !ok || !ValidID(id) || strings.ContainsAny(name, `/\\`) {
		return errors.New("nama profil tidak valid")
	}
	conn := newConnection(os.Stdin, os.Stdout)
	// WebView2 must not spawn before the parent assigns this process to its job.
	start, err := conn.receive()
	if err != nil {
		return fmt.Errorf("memulai profil: %w", err)
	}
	if start.Action != "start" {
		return errors.New("perintah pertama profil harus start")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer os.Stdin.Close()
	sounds := NotificationSoundsPayload{
		Message: NotificationSoundChannel{Mode: SoundModeDefault, Preset: MessageSoundPresets[0], Volume: 100},
		Call:    NotificationSoundChannel{Mode: SoundModeDefault, Preset: CallSoundPresets[0], Volume: 100},
		Volumes: DefaultVolumes(),
	}
	if start.Sounds != nil {
		sounds = *start.Sounds
	}
	w := &worker{conn: conn, pages: map[*mygo.Page]struct{}{}, ctx: ctx, theme: start.Theme, sounds: sounds, userscripts: start.Userscripts, name: name, features: featuresFromCommand(start), waiting: map[string]bool{}}
	// Keep the process identity stable while routing all data to one root.
	mygo.App.SetName(name)
	root := os.Getenv(EnvProfileData)
	if !filepath.IsAbs(root) || filepath.Base(filepath.Clean(root)) != id {
		return errors.New("direktori data profil tidak valid")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("membuat direktori profil: %w", err)
	}
	mygo.App.SetPath(mygo.PathUserData, root)
	// MyGo writes its crash log below the app name in roaming AppData, and the
	// name here is the worker's. Keep it in the data root: a stray
	// AppData\<profile name> would collide with the workspace's migration.
	logs := filepath.Join(root, "logs")
	// Path returns an override without creating it, and MyGo's crash log only
	// opens <dir>/crash.log: without the directory the log is silently off.
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return fmt.Errorf("membuat direktori log profil: %w", err)
	}
	mygo.App.SetPath(mygo.PathLogs, logs)
	if err := os.Setenv("WEBVIEW2_USER_DATA_FOLDER", filepath.Join(root, "WebView2")); err != nil {
		return fmt.Errorf("mengatur direktori WebView2: %w", err)
	}
	w.downloads = newDownloadManager(conn.send, filepath.Join(root, "downloads.json"))
	w.downloads.setConfirm(w.confirmDownload)
	w.downloads.setAllowStart(w.mainReady.Load)
	w.downloads.setSortByType(start.SortDownloads)
	w.downloads.setSortByChat(start.SortChats)
	w.gm = newGMStorage(filepath.Join(root, "userscript-storage.json"))
	// Windows creates one WebView2 environment per process, from the app's
	// first language, when the first window is made: this has to run before,
	// and changing it later needs a new worker. The user's languages follow
	// as fallbacks, so Indonesian leads the requests.
	mygo.App.SetLanguages("id")
	w.downloads.setChatName(func() string {
		name, _ := w.activeChat.Load().(string)
		return name
	})
	mygo.Bind(&ProfileBridge{conn: conn, gm: w.gm, ctx: ctx, soundData: w.soundData, onWaiting: w.setWaiting, onChat: func(name string) {
		w.activeChat.Store(name)
	}})
	mygo.App.WhenReady(func() { w.open(cancel) })
	return mygo.App.Run()
}

// pruneLegacySkeleton removes the empty WebView2 directory MyGo pre-creates at
// the legacy root before it honors the user-data-folder override from the
// workspace. os.Remove only deletes empty directories, so any real data still
// living there is left alone.
func pruneLegacySkeleton(name string) {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		dir = os.TempDir()
	}
	legacy := filepath.Join(dir, name)
	_ = os.Remove(filepath.Join(legacy, "WebView2"))
	_ = os.Remove(legacy)
}

func (w *worker) open(cancel context.CancelFunc) {
	// Popup pages need the same origin and permission policy before navigation.
	mygo.App.OnWindowCreated(func(win *mygo.Window) { w.configureWindow(win) })
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: "WhatsApp", Width: 1100, Height: 700,
		Hidden: true, Frameless: true, SkipTaskbar: true,
		BackgroundColor: "#111b21",
		Page: mygo.PageOptions{
			PreloadScript:  w.preload(),
			TrustedOrigins: []string{whatsappOrigin},
			ZoomControl:    true,
			// The workspace offers the inspector to users of release builds.
			DevTools: mygo.DevToolsEnabled,

			// Profiles keep syncing while their tab is hidden or the app is in the tray.
			// WebView2 takes this setting from the first page in the worker.
			BackgroundThrottling: mygo.ThrottlingOff,
		},
	})
	win.OnClosed(cancel)
	w.page = win.Page()
	w.page.OnDOMReady(func() {
		go w.applyUserscripts(RunAtDocumentEnd)
	})
	w.page.OnDidFinishLoad(func() {
		w.resetLoadRetry()
		w.mainReady.Store(true)
		pruneLegacySkeleton(w.name)
		go w.applyTheme()
		go w.applyUserscripts("")
	})
	w.page.OnDidFailLoad(func(err *mygo.LoadError) {
		w.report(fmt.Errorf("WhatsApp gagal dimuat: %v", err))
		w.scheduleReload()
	})
	if err := w.conn.send(Message{Kind: "ready", HWND: win.NativeHandle()}); err != nil {
		log.Printf("kanal workspace terputus: %v", err)
		mygo.App.Quit()
		return
	}
	w.downloads.announce()
	if err := w.page.LoadURL(whatsappOrigin + "/"); err != nil {
		w.report(err)
	}
	go w.readCommands(cancel)
}

func (w *worker) configureWindow(win *mygo.Window) {
	page := win.Page()
	w.pagesMu.Lock()
	w.pages[page] = struct{}{}
	w.pagesMu.Unlock()
	win.OnClosed(func() {
		w.pagesMu.Lock()
		delete(w.pages, page)
		w.pagesMu.Unlock()
	})
	w.configurePage(page)
}

// setWaiting updates the profile's waiting-for-reply chat set and tells the
// workspace.
func (w *worker) setWaiting(chat string, waiting bool) {
	w.waitingMu.Lock()
	if prev, ok := w.waiting[chat]; ok == waiting && prev == waiting {
		w.waitingMu.Unlock()
		return
	}
	if waiting {
		w.waiting[chat] = true
	} else {
		delete(w.waiting, chat)
	}
	names := make([]string, 0, len(w.waiting))
	for name := range w.waiting {
		names = append(names, name)
	}
	w.waitingMu.Unlock()
	_ = w.conn.send(Message{Kind: "waiting", Waiting: names})
}

func (w *worker) configurePage(page *mygo.Page) {
	page.SetPermissionHandler(requestPermission)
	// The main page and call popups share this download policy.
	w.downloads.track(page)
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if isWhatsApp(e.URL) || (w.page != nil && page != w.page && isAppNavigation(e.URL)) {
			return
		}
		e.PreventDefault()
		if e.UserInitiated {
			w.openExternal(e.URL)
		}
	})
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if isAppNavigation(req.URL) {
			// MyGo adopts the popup into the worker's WebView2 environment,
			// preserving its session and window.opener. Calls run in such a
			// popup, so it needs the same preload and origin policy.
			return &mygo.WindowOptions{
				Title: "WhatsApp", Width: req.Width, Height: req.Height,
				Page: mygo.PageOptions{
					PreloadScript:  w.preload(),
					TrustedOrigins: []string{whatsappOrigin},
					ZoomControl:    true,
				},
			}
		}
		w.openExternal(req.URL)
		return nil
	})
}

func (w *worker) readCommands(cancel context.CancelFunc) {
	defer mygo.App.Quit()
	// Unblock pending WebView callbacks before asking MyGo to close windows.
	defer cancel()
	for {
		cmd, err := w.conn.receive()
		if err != nil {
			if !errors.Is(err, io.EOF) && w.ctx.Err() == nil {
				w.report(err)
			}
			return
		}
		switch cmd.Action {
		case "reload":
			w.resetLoadRetry()
			w.page.Reload()
		case "exportChat":
			w.evalPages("window.__workspaceExportCurrentChat?.()")
		case "exportAll":
			w.evalPages("window.__workspaceBulkExportChats?.()")
		case "navigate":
			if err := w.page.LoadURL(cmd.URL); err != nil {
				w.report(err)
			}
		case "snapshot":
			// The workspace shows the result behind its dialogs before hiding
			// this window, so it must not hold up reload or quit.
			go w.snapshot(cmd)
		case "theme":
			w.themeMu.Lock()
			w.theme = cmd.Theme
			w.themeMu.Unlock()
			w.applyTheme()
		case "userscripts":
			w.userscriptsMu.Lock()
			w.userscripts = slices.Clone(cmd.Userscripts)
			w.userscriptsMu.Unlock()
			go w.applyUserscripts("")
		case "sounds":
			if cmd.Sounds != nil {
				w.soundsMu.Lock()
				w.sounds = *cmd.Sounds
				w.soundsMu.Unlock()
				go w.applySounds()
			}
		case "features":
			w.featuresMu.Lock()
			w.features = featuresFromCommand(cmd)
			w.featuresMu.Unlock()
			w.downloads.setSortByType(cmd.SortDownloads)
			w.downloads.setSortByChat(cmd.SortChats)
			go w.applyFeatures()
		case "click":
			token, err := json.Marshal(cmd.Token)
			if err != nil {
				w.report(err)
				continue
			}
			ctx, cancel := context.WithTimeout(w.ctx, 5*time.Second)
			_, err = w.page.EvalContext(ctx, "window.__workspaceNotificationClick?.("+string(token)+")")
			cancel()
			if err != nil && w.ctx.Err() == nil {
				w.report(err)
			}
		case "media":
			// Enumeration may wait for a permission prompt, so it must not
			// hold up reload or quit.
			go w.answerMedia(cmd)
		case "setmedia":
			go w.answerSetMedia(cmd)
		case "setdownloaddir":
			// The folder is this profile's own; the workspace only chose it.
			msg := Message{Kind: "downloads", ID: cmd.ID}
			if err := w.downloads.setDir(cmd.Dir); err != nil {
				msg.Err = err.Error()
			} else {
				msg.Dir = w.downloads.downloadDir()
			}
			w.reply(msg)
		case "downloadreply":
			if ch, ok := w.pendingDownloads.LoadAndDelete(cmd.ID); ok {
				select {
				case ch.(chan Command) <- cmd:
				default:
				}
			}
		case "devtools":
			// WebView2 opens the inspector in a window of its own and reports
			// success by setting the flag; a closed flag means the runtime
			// refused, which the user has to see.
			w.page.OpenDevTools()
			if !w.page.IsDevToolsOpened() {
				w.report(errors.New("DevTools tidak dapat dibuka"))
			}
		default:
			w.report(errors.New("profil sudah dimulai"))
			return
		}
	}
}

func (w *worker) confirmDownload(req DownloadPrompt) downloadDecision {
	ch := make(chan Command, 1)
	w.pendingDownloads.Store(req.ID, ch)
	defer w.pendingDownloads.Delete(req.ID)

	if err := w.conn.send(Message{Kind: "download_ask", ID: req.ID, Prompt: &req}); err != nil {
		return downloadDecision{}
	}

	var decision downloadDecision
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(5 * time.Minute)
		defer timer.Stop()
		select {
		case cmd := <-ch:
			decision = downloadDecision{
				Accept: cmd.Accept,
				Dir:    cmd.Dir,
				Name:   cmd.Name,
			}
		case <-w.ctx.Done():
		case <-timer.C:
		}
	}()
	win32.WaitWithMessagePump(done)
	return decision
}

func (w *worker) preload() string {
	w.themeMu.Lock()
	theme := w.theme
	w.themeMu.Unlock()
	if theme == "" {
		theme = ThemeSystem
	}
	gmSnapshot := "{}"
	if w.gm != nil {
		gmSnapshot = w.gm.snapshotJSON()
	}
	w.soundsMu.Lock()
	soundsJSON, _ := json.Marshal(w.sounds.ForPage())
	w.soundsMu.Unlock()
	w.featuresMu.Lock()
	features := w.features
	w.featuresMu.Unlock()
	featuresJSON, _ := json.Marshal(features)
	appearanceJSON, _ := json.Marshal(struct {
		Theme       string `json:"theme"`
		PrivacyBlur bool   `json:"privacyBlur"`
		FocusMode   bool   `json:"focusMode"`
	}{Theme: theme, PrivacyBlur: features.PrivacyBlur && !features.SafeMode, FocusMode: features.FocusMode && !features.SafeMode})
	var out strings.Builder
	out.WriteString("window.__workspaceAppearance = ")
	out.Write(appearanceJSON)
	out.WriteString(";\nwindow.__workspaceFeatures = ")
	out.Write(featuresJSON)
	out.WriteString(";\nwindow.__workspaceNotificationSounds = ")
	out.Write(soundsJSON)
	out.WriteString(";\nwindow.__workspaceGMStorage = ")
	out.WriteString(gmSnapshot)
	out.WriteString(";\n")
	out.WriteString(gmRuntimeScript)
	out.WriteByte('\n')
	out.WriteString(preloadScript)
	w.userscriptsMu.Lock()
	scripts := slices.Clone(w.userscripts)
	w.userscriptsMu.Unlock()
	for _, script := range scripts {
		if NormalizeRunAt(script.RunAt) == RunAtDocumentStart {
			out.WriteString("\n(() => {\n")
			out.WriteString(wrapUserscript(script, false))
			out.WriteString("\n})();\n")
		}
	}
	return out.String()
}

func (w *worker) soundData(kind string) string {
	w.soundsMu.Lock()
	defer w.soundsMu.Unlock()
	return w.sounds.DataForKind(kind)
}

func (w *worker) applySounds() {
	w.soundsMu.Lock()
	soundsJSON, _ := json.Marshal(w.sounds.ForPage())
	w.soundsMu.Unlock()
	w.evalPages("window.__workspaceApplyNotificationSounds?.(" + string(soundsJSON) + ")")
}

// applyFeatures pushes the feature toggles to every page of the profile.
func (w *worker) applyFeatures() {
	w.featuresMu.Lock()
	features := w.features
	w.featuresMu.Unlock()
	featuresJSON, _ := json.Marshal(features)
	appearanceJSON, _ := json.Marshal(struct {
		PrivacyBlur bool `json:"privacyBlur"`
		FocusMode   bool `json:"focusMode"`
	}{PrivacyBlur: features.PrivacyBlur && !features.SafeMode, FocusMode: features.FocusMode && !features.SafeMode})
	w.evalPages("window.__workspaceApplyFeatures?.(" + string(featuresJSON) + ");window.__workspaceApplyAppearance?.(" + string(appearanceJSON) + ");")
}

// evalPages evaluates script in every page this worker owns, ignoring pages
// that are already gone.
func (w *worker) evalPages(script string) {
	w.pagesMu.Lock()
	pages := make([]*mygo.Page, 0, len(w.pages))
	for page := range w.pages {
		if page != nil {
			pages = append(pages, page)
		}
	}
	w.pagesMu.Unlock()
	for _, page := range pages {
		ctx, cancel := context.WithTimeout(w.ctx, 5*time.Second)
		_, _ = page.EvalContext(ctx, script)
		cancel()
	}
}

// snapshot captures the page for the workspace's dialog backdrop. The child
// window is hidden while a dialog is open, so the shell paints this still
// behind the overlay instead of its own empty background.
func (w *worker) snapshot(cmd Command) {
	msg := Message{Kind: "snapshot", ID: cmd.ID}
	if w.page == nil {
		msg.Err = "halaman profil belum siap"
		_ = w.conn.send(msg)
		return
	}
	capture, err := w.page.Window().CapturePage()
	if err == nil {
		msg.Image, err = backdropJPEG(capture)
	}
	if err != nil {
		msg.Image, msg.Err = nil, err.Error()
	}
	if sendErr := w.conn.send(msg); sendErr != nil {
		w.report(fmt.Errorf("mengirim tangkapan layar profil: %w", sendErr))
	}
}

func (w *worker) applyTheme() {
	w.themeMu.Lock()
	value := w.theme
	w.themeMu.Unlock()
	if value == "" {
		return
	}
	theme, _ := json.Marshal(value)
	ctx, cancel := context.WithTimeout(w.ctx, 5*time.Second)
	defer cancel()
	_, err := w.page.EvalContext(ctx, "window.__workspaceApplyAppearance?.({theme: "+string(theme)+"})")
	if err != nil {
		if w.ctx.Err() == nil {
			w.report(fmt.Errorf("menerapkan tema WhatsApp: %w", err))
		}
		return
	}
}

func wrapUserscript(script UserscriptPayload, asyncBody bool) string {
	keyJSON, _ := json.Marshal(script.ID + ":" + script.Hash)
	nameJSON, _ := json.Marshal(script.Name)
	metaJSON, _ := json.Marshal(struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Version     string   `json:"version"`
		Description string   `json:"description"`
		Author      string   `json:"author"`
		Namespace   string   `json:"namespace"`
		Matches     []string `json:"matches"`
		RunAt       string   `json:"runAt"`
		Grants      []string `json:"grants"`
	}{
		ID:          script.ID,
		Name:        script.Name,
		Version:     script.Version,
		Description: script.Description,
		Author:      script.Author,
		Namespace:   script.Namespace,
		Matches:     script.Matches,
		RunAt:       NormalizeRunAt(script.RunAt),
		Grants:      script.Grants,
	})
	body := "  (() => {\n" + script.Code + "\n  })();\n"
	if asyncBody {
		body = "  await (async () => {\n" + script.Code + "\n  })();\n"
	}
	return "if (location.origin !== 'https://web.whatsapp.com' || window !== window.top) return '';\n" +
		"window.__workspaceUserscriptsExecuted ||= {};\n" +
		"const __key = " + string(keyJSON) + ";\n" +
		"if (window.__workspaceUserscriptsExecuted[__key]) return '';\n" +
		"window.__workspaceUserscriptsExecuted[__key] = true;\n" +
		"const __gm = window.__workspaceMakeGM ? window.__workspaceMakeGM(" + string(metaJSON) + ") : {};\n" +
		"const { GM_info, GM_getValue, GM_setValue, GM_deleteValue, GM_listValues, GM_addStyle, GM_setClipboard, GM_openInTab, GM_notification, GM_xmlhttpRequest, GM } = __gm;\n" +
		"const unsafeWindow = window;\n" +
		"try {\n" +
		body +
		"  return '';\n" +
		"} catch (err) {\n" +
		"  console.error('[Workspace Userscript]', " + string(nameJSON) + ", err);\n" +
		"  return String(err && err.message || err);\n" +
		"}"
}

func (w *worker) applyUserscripts(stage string) {
	if w.page == nil {
		return
	}
	if stage == "" && !w.mainReady.Load() {
		return
	}
	w.userscriptsMu.Lock()
	scripts := slices.Clone(w.userscripts)
	w.userscriptsMu.Unlock()
	for _, script := range scripts {
		if stage != "" && NormalizeRunAt(script.RunAt) != stage {
			continue
		}
		wrapped := wrapUserscript(script, true)
		ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
		res, err := w.page.EvalContext(ctx, wrapped)
		cancel()
		if err != nil {
			if w.ctx.Err() == nil {
				w.report(fmt.Errorf("userscript %q gagal dijalankan: %w", script.Name, err))
			}
			continue
		}
		if msg, ok := res.(string); ok && msg != "" {
			w.report(fmt.Errorf("userscript %q error: %s", script.Name, msg))
		}
	}
}

func (w *worker) report(err error) {
	if sendErr := w.conn.send(Message{Kind: "error", Body: err.Error()}); sendErr != nil {
		log.Printf("%v; kanal workspace terputus: %v", err, sendErr)
		mygo.App.Quit()
	}
}

// reply answers a media request. A broken channel ends the worker, as report does.
func (w *worker) reply(msg Message) {
	if err := w.conn.send(msg); err != nil {
		log.Printf("kanal workspace terputus: %v", err)
		mygo.App.Quit()
	}
}

// enumerate asks the page for the real WebView2 devices. Only the injected
// script can list them: the workspace process has no WebView2 environment.
func (w *worker) enumerate() (mediaList, error) {
	ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
	defer cancel()
	for {
		ready, err := w.page.EvalContext(ctx, "location.origin === 'https://web.whatsapp.com' && typeof window.__workspaceMediaDevices === 'function'")
		if err == nil && ready == true {
			break
		}
		select {
		case <-ctx.Done():
			return mediaList{}, errors.New("halaman WhatsApp belum siap untuk membaca perangkat")
		case <-time.After(200 * time.Millisecond):
		}
	}
	value, err := w.page.EvalContext(ctx, "window.__workspaceMediaDevices()")
	if err != nil {
		return mediaList{}, fmt.Errorf("membaca perangkat media: %w", err)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return mediaList{}, err
	}
	var list mediaList
	if err := json.Unmarshal(data, &list); err != nil {
		return mediaList{}, fmt.Errorf("daftar perangkat media tidak valid: %w", err)
	}
	return list, nil
}

func hasDevice(devices []MediaDevice, id string) bool {
	return slices.ContainsFunc(devices, func(d MediaDevice) bool { return d.ID == id })
}

func (w *worker) answerMedia(cmd Command) {
	reply := Message{Kind: "media", ID: cmd.ID}
	list, err := w.enumerate()
	if err != nil {
		reply.Err = err.Error()
		w.reply(reply)
		return
	}
	reply.Audio, reply.Video = list.Audio, list.Video
	reply.AudioID, reply.VideoID = list.AudioID, list.VideoID
	w.reply(reply)
}

func (w *worker) answerSetMedia(cmd Command) {
	reply := Message{Kind: "media", ID: cmd.ID, AudioID: cmd.AudioID, VideoID: cmd.VideoID}
	list, err := w.enumerate()
	if err != nil {
		reply.Err = err.Error()
		w.reply(reply)
		return
	}
	if cmd.AudioID != "" && !hasDevice(list.Audio, cmd.AudioID) {
		reply.Err = "mikrofon yang dipilih tidak tersedia"
		w.reply(reply)
		return
	}
	if cmd.VideoID != "" && !hasDevice(list.Video, cmd.VideoID) {
		reply.Err = "kamera yang dipilih tidak tersedia"
		w.reply(reply)
		return
	}
	audio, _ := json.Marshal(cmd.AudioID)
	video, _ := json.Marshal(cmd.VideoID)
	ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
	defer cancel()
	value, err := w.page.EvalContext(ctx, "window.__workspaceSetMediaDevices("+string(audio)+","+string(video)+")")
	if err != nil || value != true {
		reply.Err = fmt.Sprintf("menyimpan pilihan perangkat: %v", err)
		w.reply(reply)
		return
	}
	w.reply(reply)
}

func (w *worker) openExternal(raw string) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return
	}
	raw = StripTrackingParams(raw)
	// Launch outside the worker job so deleting a tab cannot close the user's browser.
	if err := w.conn.send(Message{Kind: "external", URL: raw}); err != nil {
		w.report(err)
	}
}

// scheduleReload retries a failed page load with a growing delay. A retry
// already waiting is left alone, so repeated failure events do not pile up.
func (w *worker) scheduleReload() {
	w.retryMu.Lock()
	defer w.retryMu.Unlock()
	if w.retryTimer != nil {
		return
	}
	w.retryCount++
	delay := reloadDelay(w.retryCount)
	w.retryTimer = time.AfterFunc(delay, func() {
		w.retryMu.Lock()
		w.retryTimer = nil
		w.retryMu.Unlock()
		if w.ctx.Err() != nil || w.page == nil {
			return
		}
		w.page.Reload()
	})
}

// resetLoadRetry cancels a pending retry and starts the backoff over.
func (w *worker) resetLoadRetry() {
	w.retryMu.Lock()
	defer w.retryMu.Unlock()
	if w.retryTimer != nil {
		w.retryTimer.Stop()
		w.retryTimer = nil
	}
	w.retryCount = 0
}

// Keep the tab on WhatsApp; auxiliary origins are allowed in popups and frames.
func isWhatsApp(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil &&
		(u.Port() == "" || u.Port() == "443") && strings.EqualFold(u.Hostname(), "web.whatsapp.com")
}

func isAppNavigation(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "web.whatsapp.com", "webtp.whatsapp.net", "flows.whatsapp.net":
		return true
	default:
		return false
	}
}

func requestPermission(req mygo.PermissionRequest) bool {
	if req.Origin != whatsappOrigin {
		return false
	}
	for _, permission := range req.Permissions {
		switch permission {
		case mygo.PermissionNotifications, mygo.PermissionMicrophone, mygo.PermissionCamera:
		default:
			return false
		}
	}
	return true
}
