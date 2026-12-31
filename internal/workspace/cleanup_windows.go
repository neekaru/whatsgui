package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type storedState struct {
	State
	DeletedIDs []string `json:"deletedIds,omitempty"`
}

// cleanupDeleted removes queued profile data off the workspace lock. Deleted
// tabs never become live tabs again merely because a previous process still
// owns a file.
func (w *Workspace) cleanupDeleted() error {
	w.mu.Lock()
	ids := slices.Clone(w.deletedIDs)
	w.mu.Unlock()
	var failures []error
	for _, id := range ids {
		var err error
		for _, dir := range w.profileDataDirs(id) {
			err = errors.Join(err, removeProfile(dir, profileName(id)))
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("data profil %s: %w", id, err))
			continue
		}
		w.mu.Lock()
		if !slices.Contains(w.deletedIDs, id) {
			w.mu.Unlock()
			continue
		}
		previous := w.deletedIDs
		w.deletedIDs = slices.DeleteFunc(slices.Clone(previous), func(deleted string) bool { return deleted == id })
		if err := w.save(w.data); err != nil {
			w.deletedIDs = previous
			w.mu.Unlock()
			return err
		}
		w.mu.Unlock()
	}
	return errors.Join(failures...)
}

func removeProfile(dir, name string) error {
	err := os.RemoveAll(dir)
	if err == nil {
		return nil
	}
	if !fileBusy(err) {
		return err
	}
	// Upgrade recovery: pre-job workers may have left an orphan browser alive.
	// Match the exact user-data directory; never kill all WebView2/Edge processes.
	if err := stopOrphanBrowser(filepath.Join(dir, "WebView2"), name); err != nil {
		return err
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		err = os.RemoveAll(dir)
		if err == nil || !fileBusy(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func fileBusy(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

func stopOrphanBrowser(dataDir, name string) error {
	snapshotTime := time.Now().UnixNano()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return fmt.Errorf("mendaftar proses Windows: %w", err)
	}
	defer windows.CloseHandle(snapshot)

	pids := make(map[uint32]struct{})
	var browsers []struct{ pid, parent uint32 }
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		pids[entry.ProcessID] = struct{}{}
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "msedgewebview2.exe") {
			browsers = append(browsers, struct{ pid, parent uint32 }{entry.ProcessID, entry.ParentProcessID})
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return fmt.Errorf("mendaftar proses Windows: %w", err)
	}

	root := strings.TrimRight(dataDir, `\`)
	profilePath := root + `\EBWebView`
	checkedWorker := false
	for _, browser := range browsers {
		if _, alive := pids[browser.parent]; alive {
			continue
		}
		process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, browser.pid)
		if err != nil {
			continue
		}
		defer windows.CloseHandle(process)

		// Do not terminate a replacement process if the snapshot PID was reused.
		var created, exited, kernel, user windows.Filetime
		if err := windows.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil || created.Nanoseconds() > snapshotTime {
			continue
		}
		path := browserDataPath(processArguments(process))
		if !strings.EqualFold(path, root) && !strings.EqualFold(path, profilePath) {
			continue
		}
		if !checkedWorker {
			if profileWorkerRunning(pids, name) {
				return errors.New("profil masih digunakan oleh proses lain")
			}
			checkedWorker = true
		}
		if err := windows.TerminateProcess(process, 1); err != nil {
			if status, _ := windows.WaitForSingleObject(process, 0); status != windows.WAIT_OBJECT_0 {
				return fmt.Errorf("menutup browser profil lama: %w", err)
			}
		}
	}
	return nil
}

func browserDataPath(args []string) string {
	var path string
	for _, arg := range args {
		switch flag, value, _ := strings.Cut(arg, "="); flag {
		case "--type":
			return ""
		case "--user-data-dir":
			path = strings.TrimRight(value, `\`)
		}
	}
	return path
}

func profileWorkerRunning(pids map[uint32]struct{}, name string) bool {
	for pid := range pids {
		process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			continue
		}
		args := processArguments(process)
		windows.CloseHandle(process)
		if len(args) == 2 && args[0] == "--profile" && strings.EqualFold(args[1], name) {
			return true
		}
	}
	return false
}

func processArguments(process windows.Handle) []string {
	var size uint32
	// Windows returns a UNICODE_STRING and its UTF-16 data in the same buffer.
	const info = windows.ProcessCommandLineInformation
	_ = windows.NtQueryInformationProcess(process, info, nil, 0, &size)
	if uintptr(size) < unsafe.Sizeof(windows.NTUnicodeString{}) {
		return nil
	}
	data := make([]byte, size)
	if err := windows.NtQueryInformationProcess(process, info, unsafe.Pointer(&data[0]), size, nil); err != nil {
		return nil
	}
	args, err := windows.DecomposeCommandLine((*windows.NTUnicodeString)(unsafe.Pointer(&data[0])).String())
	if err != nil || len(args) == 0 {
		return nil
	}
	return args[1:]
}
