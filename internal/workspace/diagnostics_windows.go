package workspace

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

// browserArguments builds WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS for a profile
// worker. Autoplay stays on so background profiles keep playing notifications.
func browserArguments(f FeatureSettings) string {
	args := []string{"--autoplay-policy=no-user-gesture-required"}
	if f.DisableGpu {
		args = append(args, "--disable-gpu")
	}
	if f.ProcessPerSite {
		args = append(args, "--process-per-site")
	}
	if proxy := strings.TrimSpace(f.Proxy); proxy != "" {
		args = append(args, "--proxy-server="+proxy)
	}
	return strings.Join(args, " ")
}

// validProxy accepts host:port, http(s)://host:port and socks5://host:port.
func validProxy(raw string) bool {
	value := strings.TrimSpace(raw)
	if value == "" || strings.ContainsAny(value, " \t\r\n\"'") {
		return false
	}
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.Port() == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return false
	}
	if _, err := net.LookupPort("tcp", u.Port()); err != nil {
		return false
	}
	return true
}

// Diagnostics returns a copyable summary of the running app without any chat
// content: version, platform, paths, feature toggles and memory use.
func (w *Workspace) Diagnostics() string {
	w.mu.Lock()
	names := make([]string, 0, len(w.data.Tabs))
	for _, tab := range w.data.Tabs {
		names = append(names, fmt.Sprintf("%s (unread %d)", tab.Name, tab.Unread))
	}
	active := w.data.ActiveID
	running := len(w.processes)
	features := w.features
	w.mu.Unlock()

	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	featuresJSON, _ := json.Marshal(features)
	userData, _ := mygo.App.Path(mygo.PathUserData)

	var b strings.Builder
	fmt.Fprintf(&b, "WhatsGUI %s\n", strings.TrimPrefix(mygo.App.Version(), "v"))
	fmt.Fprintf(&b, "OS: %s/%s, Go %s\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
	fmt.Fprintf(&b, "User data: %s\n", userData)
	fmt.Fprintf(&b, "Tabs: %d (active %s, running %d)\n", len(names), active, running)
	for _, name := range names {
		fmt.Fprintf(&b, "  - %s\n", name)
	}
	fmt.Fprintf(&b, "Features: %s\n", featuresJSON)
	fmt.Fprintf(&b, "Memory: alloc %.1f MiB, sys %.1f MiB, gc %d\n", float64(stats.Alloc)/(1<<20), float64(stats.Sys)/(1<<20), stats.NumGC)
	return b.String()
}

// CacheSize returns the total size of the cache directories of every profile.
func (w *Workspace) CacheSize() int64 {
	w.mu.Lock()
	dirs := make([]string, 0, len(w.data.Tabs))
	for _, tab := range w.data.Tabs {
		dirs = append(dirs, w.profileDir(tab.ID))
	}
	w.mu.Unlock()
	var total int64
	for _, dir := range dirs {
		total += cacheDirSize(dir)
	}
	return total
}

func cacheDirSize(dir string) int64 {
	base := cacheBase(dir)
	var total int64
	for _, name := range cacheDirectories {
		_ = filepath.WalkDir(filepath.Join(base, name), func(_ string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if info, err := entry.Info(); err == nil {
				total += info.Size()
			}
			return nil
		})
	}
	return total
}

// profileCacheExists reports whether a profile already has a WebView2 folder.
func profileCacheExists(dir string) bool {
	_, err := os.Stat(filepath.Join(cacheBase(dir), "Default"))
	return err == nil
}
