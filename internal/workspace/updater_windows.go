package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const githubReleasesURL = "https://api.github.com/repos/neekaru/whatsgui/releases?per_page=30"

// UpdateInfo describes the latest available release compared against the running app.
type UpdateInfo struct {
	Available      bool   `json:"available"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	Notes          string `json:"notes"`
	PublishedAt    string `json:"publishedAt"`
	ReleaseURL     string `json:"releaseUrl"`
	DownloadURL    string `json:"downloadUrl"`
	AssetName      string `json:"assetName"`
	CanAutoInstall bool   `json:"canAutoInstall"`
	AutoEnabled    bool   `json:"autoEnabled"`
}

// UpdateProgress reports progress while downloading or installing a signed update.
type UpdateProgress struct {
	Stage      string `json:"stage"`
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
	Error      string `json:"error,omitempty"`
}

// UpdateAvailable notifies the UI when a startup check finds a newer version.
var UpdateAvailable = mygo.NewEvent[UpdateInfo]("updateAvailable")

// UpdateProgressChanged notifies the UI during in-app update download and install.
var UpdateProgressChanged = mygo.NewEvent[UpdateProgress]("updateProgressChanged")

type updaterState struct {
	mu          sync.Mutex
	pending     *mygo.Update
	latest      UpdateInfo
	installing  bool
	releaseHTTP *http.Client
}

func newUpdaterState() *updaterState {
	return &updaterState{
		releaseHTTP: &http.Client{Timeout: 10 * time.Second},
	}
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	PublishedAt string        `json:"published_at"`
	HTMLURL     string        `json:"html_url"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// AppVersion returns the running application version string.
func (w *Workspace) AppVersion() string {
	v := strings.TrimSpace(mygo.App.Version())
	if v == "" {
		return "0.1.0"
	}
	return strings.TrimPrefix(v, "v")
}

// CheckForUpdates checks for a newer release via MyGo's signed updater when
// configured, falling back to the public GitHub Releases API.
func (w *Workspace) CheckForUpdates() (UpdateInfo, error) {
	current := w.AppVersion()
	autoEnabled := mygo.Updater.Enabled()
	info := UpdateInfo{
		CurrentVersion: current,
		LatestVersion:  current,
		AutoEnabled:    autoEnabled,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if autoEnabled {
		up, err := mygo.Updater.Check(ctx)
		if err == nil {
			if up == nil {
				w.setUpdaterResult(nil, info)
				return info, nil
			}
			info.Available = true
			info.LatestVersion = strings.TrimPrefix(up.Version, "v")
			info.Notes = up.Notes
			if info.Notes == "" {
				// Signed builds without an embedded changelog still show release
				// notes from the GitHub releases the update feed publishes.
				if rels, err := fetchGitHubReleases(ctx, w.updater.releaseHTTP, githubReleasesURL); err == nil {
					info.Notes = changelogSince(rels, current, up.Version)
				}
			}
			if !up.Date.IsZero() {
				info.PublishedAt = up.Date.Format(time.RFC3339)
			}
			info.ReleaseURL = "https://github.com/neekaru/whatsgui/releases/latest"
			info.CanAutoInstall = true
			w.setUpdaterResult(up, info)
			return info, nil
		}
	}

	rels, err := fetchGitHubReleases(ctx, w.updater.releaseHTTP, githubReleasesURL)
	if err != nil {
		return UpdateInfo{}, err
	}
	rel, notes, available := pickGitHubUpdate(rels, current)
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if latest == "" {
		latest = current
	}
	assetName, downloadURL := pickReleaseAsset(rel.Assets, runtime.GOARCH)
	info.LatestVersion = latest
	info.Notes = notes
	info.PublishedAt = rel.PublishedAt
	info.ReleaseURL = rel.HTMLURL
	info.AssetName = assetName
	info.DownloadURL = downloadURL
	info.Available = available
	w.setUpdaterResult(nil, info)
	return info, nil
}

// InstallUpdate installs a signed update and relaunches when supported, or
// opens the GitHub release installer download in the user's browser.
func (w *Workspace) InstallUpdate() error {
	w.updater.mu.Lock()
	if w.updater.installing {
		w.updater.mu.Unlock()
		return errors.New("pembaruan sedang berlangsung")
	}
	up := w.updater.pending
	latest := w.updater.latest
	if up == nil {
		w.updater.mu.Unlock()
		target := latest.DownloadURL
		if target == "" {
			target = latest.ReleaseURL
		}
		if target == "" {
			return errors.New("tautan pembaruan tidak tersedia")
		}
		return mygo.Shell.OpenExternal(target)
	}
	w.updater.installing = true
	w.updater.mu.Unlock()

	emitProgress := func(p UpdateProgress) {
		if w.window != nil && !w.window.IsDestroyed() {
			_ = UpdateProgressChanged.Emit(w.window, p)
		}
	}

	go func() {
		emitProgress(UpdateProgress{Stage: "downloading"})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		err := up.Install(ctx, func(downloaded, total int64) {
			emitProgress(UpdateProgress{Stage: "downloading", Downloaded: downloaded, Total: total})
		})
		cancel()
		if err != nil {
			w.updater.mu.Lock()
			w.updater.installing = false
			w.updater.mu.Unlock()
			emitProgress(UpdateProgress{Stage: "error", Error: err.Error()})
			return
		}
		emitProgress(UpdateProgress{Stage: "ready"})
		if w.close() {
			mygo.App.Relaunch()
		}
	}()
	return nil
}

func (w *Workspace) setUpdaterResult(up *mygo.Update, info UpdateInfo) {
	w.updater.mu.Lock()
	w.updater.pending = up
	w.updater.latest = info
	w.updater.mu.Unlock()
}

func (w *Workspace) checkUpdatesOnStartup() {
	time.Sleep(4 * time.Second)
	if w.closing.Load() {
		return
	}
	info, err := w.CheckForUpdates()
	if err != nil || !info.Available || w.closing.Load() {
		return
	}
	if w.window != nil && !w.window.IsDestroyed() {
		_ = UpdateAvailable.Emit(w.window, info)
	}
}

func fetchGitHubReleases(ctx context.Context, client *http.Client, endpoint string) ([]githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "whatsgui-updater")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("memeriksa rilis terbaru: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub Releases mengembalikan status %d", resp.StatusCode)
	}
	var rels []githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rels); err != nil {
		return nil, fmt.Errorf("membaca metadata rilis: %w", err)
	}
	return rels, nil
}

// pickGitHubUpdate returns the newest published release, the changelog of every
// release newer than current up to it (newest first, as mygo's updater does),
// and whether a newer release exists.
func pickGitHubUpdate(rels []githubRelease, current string) (githubRelease, string, bool) {
	var latest githubRelease
	found := false
	for _, r := range rels {
		if r.Draft || r.Prerelease || strings.TrimSpace(r.TagName) == "" {
			continue
		}
		if !found || mygo.CompareUpdateVersions(r.TagName, latest.TagName) > 0 {
			latest, found = r, true
		}
	}
	if !found {
		return latest, "", false
	}
	if mygo.CompareUpdateVersions(latest.TagName, current) <= 0 {
		return latest, latest.Body, false
	}
	notes := changelogSince(rels, current, latest.TagName)
	if notes == "" {
		notes = latest.Body
	}
	return latest, notes, true
}

// changelogSince returns the notes of every published release newer than
// current up to latest, newest first, each under its "## <version>" heading.
func changelogSince(rels []githubRelease, current, latest string) string {
	var newer []githubRelease
	for _, r := range rels {
		if r.Draft || r.Prerelease || strings.TrimSpace(r.TagName) == "" || strings.TrimSpace(r.Body) == "" {
			continue
		}
		if mygo.CompareUpdateVersions(r.TagName, current) > 0 && mygo.CompareUpdateVersions(r.TagName, latest) <= 0 {
			newer = append(newer, r)
		}
	}
	slices.SortFunc(newer, func(a, b githubRelease) int {
		return mygo.CompareUpdateVersions(b.TagName, a.TagName)
	})
	var b strings.Builder
	for _, r := range newer {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("## ")
		b.WriteString(strings.TrimPrefix(strings.TrimSpace(r.TagName), "v"))
		b.WriteString("\n\n")
		b.WriteString(strings.TrimSpace(r.Body))
	}
	return b.String()
}

func pickReleaseAsset(assets []githubAsset, arch string) (name, url string) {
	lowerArch := strings.ToLower(arch)
	// Prefer Windows NSIS installer matching current architecture, then portable zip.
	for _, a := range assets {
		lower := strings.ToLower(a.Name)
		if strings.Contains(lower, "setup") && strings.HasSuffix(lower, ".exe") && strings.Contains(lower, lowerArch) {
			return a.Name, a.BrowserDownloadURL
		}
	}
	for _, a := range assets {
		lower := strings.ToLower(a.Name)
		if strings.HasSuffix(lower, ".zip") && strings.Contains(lower, lowerArch) {
			return a.Name, a.BrowserDownloadURL
		}
	}
	for _, a := range assets {
		lower := strings.ToLower(a.Name)
		if strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".zip") {
			return a.Name, a.BrowserDownloadURL
		}
	}
	return "", ""
}
