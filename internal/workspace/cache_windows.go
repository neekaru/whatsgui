package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// cacheDirectories are the WebView2 paths that hold downloaded web content
// only. Cookies, Local Storage, Session Storage, IndexedDB and service
// worker registrations live elsewhere and must survive a cache clear, or
// the user would be signed out of WhatsApp.
var cacheDirectories = []string{
	filepath.Join("Default", "Cache"),
	filepath.Join("Default", "Code Cache"),
	filepath.Join("Default", "GPUCache"),
	filepath.Join("Default", "DawnGraphiteCache"),
	filepath.Join("Default", "DawnWebGPUCache"),
	"ShaderCache",
	"GrShaderCache",
	"GPUPersistentCache",
}

// cacheBase locates the WebView2 browser profile below a profile root. MyGo
// hands WebView2 the profile's WebView2 directory; the runtime keeps the
// browser profile in EBWebView below it.
func cacheBase(dir string) string {
	base := filepath.Join(dir, "WebView2")
	if _, err := os.Stat(filepath.Join(base, "EBWebView")); err == nil {
		base = filepath.Join(base, "EBWebView")
	}
	return base
}

// clearCache deletes the downloaded content of one profile. Its worker must
// be stopped first: WebView2 keeps these files mapped while it runs. Sharing
// violations are retried for up to three seconds and otherwise returned.
func clearCache(dir string) error {
	base := cacheBase(dir)
	// Deleting nothing because the profile moved would report a false success.
	if _, err := os.Stat(filepath.Join(base, "Default")); err != nil {
		return fmt.Errorf("folder data profil tidak ditemukan: %w", err)
	}
	var failures []error
	deadline := time.Now().Add(3 * time.Second)
	for _, name := range cacheDirectories {
		path := filepath.Join(base, name)
		for {
			err := os.RemoveAll(path)
			if err == nil {
				break
			}
			if !fileBusy(err) || !time.Now().Before(deadline) {
				failures = append(failures, fmt.Errorf("%s: %w", name, err))
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	return errors.Join(failures...)
}

// pruneProfileCache removes cache files last modified before cutoff from one
// profile. Session data (IndexedDB, Cookies, Local Storage) lives outside
// cacheDirectories and is never touched.
func pruneProfileCache(dir string, cutoff time.Time) error {
	base := cacheBase(dir)
	if _, err := os.Stat(base); err != nil {
		return nil
	}
	var failures []error
	for _, name := range cacheDirectories {
		root := filepath.Join(base, name)
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil || !info.ModTime().Before(cutoff) {
				return nil
			}
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) && !fileBusy(err) {
				failures = append(failures, fmt.Errorf("%s: %w", path, err))
			}
			return nil
		})
	}
	return errors.Join(failures...)
}

// autoPruneCaches clears cache files older than 30 days at startup when the
// feature is enabled.
func (w *Workspace) autoPruneCaches() {
	if w.safeMode || !w.Features().AutoCleanupCache {
		return
	}
	w.mu.Lock()
	dirs := make([]string, 0, len(w.data.Tabs))
	for _, tab := range w.data.Tabs {
		dirs = append(dirs, w.profileDir(tab.ID))
	}
	w.mu.Unlock()
	cutoff := time.Now().AddDate(0, 0, -30)
	for _, dir := range dirs {
		_ = pruneProfileCache(dir, cutoff)
	}
}

// The profile worker is stopped before this is called.
func clearProfileCache(dir, name string) error {
	err := clearCache(dir)
	if !fileBusy(err) {
		return err
	}
	// Old WebView2 browsers may outlive their worker and keep cache open.
	if recoveryErr := stopOrphanBrowser(filepath.Join(dir, "WebView2"), name); recoveryErr != nil {
		return errors.Join(err, recoveryErr)
	}
	return clearCache(dir)
}
