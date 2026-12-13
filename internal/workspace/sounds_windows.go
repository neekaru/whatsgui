package workspace

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"whatsappgui-new/internal/profile"
)

type NotificationSoundUpdate struct {
	ProfileID string                            `json:"profileId"`
	Settings  profile.NotificationSoundSettings `json:"settings"`
}

var NotificationSoundsChanged = mygo.NewEvent[NotificationSoundUpdate]("notificationSoundsChanged")

type notificationSoundStore struct {
	mu       sync.Mutex
	file     string
	dir      string
	settings profile.NotificationSoundSettings
	loaded   bool
	loadErr  error
	picks    map[string]soundPick
	sequence int
}

type soundPick struct {
	path string
	id   int
}

func newNotificationSoundStore(root string) *notificationSoundStore {
	return &notificationSoundStore{
		file: filepath.Join(root, "notification-sounds.json"),
		dir:  filepath.Join(root, "sounds"),
	}
}

// Seed existing tabs once. The settings file is written last so a partial
// copy can resume without overwriting a profile's own choices.
func (w *Workspace) migrateNotificationSounds(root string) error {
	legacy := newNotificationSoundStore(root)
	data, err := os.ReadFile(legacy.file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, store := range w.sounds {
		if _, err := os.Stat(store.file); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(store.dir, 0o700); err != nil {
			return err
		}
		for _, kind := range []string{profile.SoundKindMessage, profile.SoundKindCall} {
			src := legacy.customFilePathLocked(kind, "")
			if src == "" {
				continue
			}
			info, err := os.Stat(src)
			if err != nil {
				return err
			}
			if info.Size() > profile.MaxNotificationSoundBytes {
				return errors.New("ukuran berkas audio melebihi batas 7 MB")
			}
			audio, err := os.ReadFile(src)
			if err != nil {
				return err
			}
			if err := writeFileAtomic(filepath.Join(store.dir, filepath.Base(src)), audio); err != nil {
				return err
			}
		}
		if err := writeFileAtomic(store.file, data); err != nil {
			return err
		}
	}
	return os.Rename(legacy.file, legacy.file+".migrated")
}

func (s *notificationSoundStore) ensureLoadedLocked() (profile.NotificationSoundSettings, error) {
	if s.loaded {
		return s.settings, s.loadErr
	}
	s.loaded = true
	data, err := os.ReadFile(s.file)
	if errors.Is(err, os.ErrNotExist) {
		s.settings = profile.DefaultNotificationSoundSettings()
		return s.settings, nil
	}
	if err != nil {
		s.settings = profile.DefaultNotificationSoundSettings()
		s.loadErr = err
		return s.settings, err
	}
	var raw profile.NotificationSoundSettings
	if err := json.Unmarshal(data, &raw); err != nil {
		s.settings = profile.DefaultNotificationSoundSettings()
		s.loadErr = fmt.Errorf("notification-sounds.json tidak valid: %w", err)
		return s.settings, s.loadErr
	}
	normalized, err := profile.NormalizeNotificationSoundSettings(raw)
	if err != nil {
		s.settings = profile.DefaultNotificationSoundSettings()
		s.loadErr = fmt.Errorf("notification-sounds.json tidak valid: %w", err)
		return s.settings, s.loadErr
	}
	// If a custom file was removed externally, keep the app working cleanly.
	if normalized.Message.Mode == profile.SoundModeCustom && s.customFilePathLocked(profile.SoundKindMessage, normalized.Message.FileName) == "" {
		normalized.Message.Mode = profile.SoundModeDefault
		normalized.Message.FileName = ""
		normalized.Message.MimeType = ""
	}
	if normalized.Call.Mode == profile.SoundModeCustom && s.customFilePathLocked(profile.SoundKindCall, normalized.Call.FileName) == "" {
		normalized.Call.Mode = profile.SoundModeDefault
		normalized.Call.FileName = ""
		normalized.Call.MimeType = ""
	}
	s.settings = normalized
	return s.settings, nil
}

func (s *notificationSoundStore) customFilePathLocked(kind, fileName string) string {
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext != "" {
		candidate := filepath.Join(s.dir, kind+ext)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return ""
	}
	prefix := kind + "."
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(strings.ToLower(entry.Name()), prefix) {
			return filepath.Join(s.dir, entry.Name())
		}
	}
	return ""
}

func (s *notificationSoundStore) removeKindFilesLocked(kind, keep string) error {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	prefix := kind + "."
	for _, entry := range entries {
		if entry.IsDir() || strings.EqualFold(entry.Name(), keep) {
			continue
		}
		if strings.HasPrefix(strings.ToLower(entry.Name()), prefix) {
			if err := os.Remove(filepath.Join(s.dir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func (s *notificationSoundStore) saveLocked(settings profile.NotificationSoundSettings) error {
	if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(s.file, data); err != nil {
		return err
	}
	s.settings = settings
	s.loaded = true
	s.loadErr = nil
	return nil
}

func (s *notificationSoundStore) get() (profile.NotificationSoundSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ensureLoadedLocked()
}

func (s *notificationSoundStore) set(next profile.NotificationSoundSettings) (profile.NotificationSoundSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.ensureLoadedLocked()
	if err != nil {
		return profile.NotificationSoundSettings{}, err
	}
	// Validate both drafts before replacing either file. A path can only come
	// from this profile's native picker, never from the webview.
	changes := []struct {
		kind   string
		next   *profile.NotificationSoundChoice
		before profile.NotificationSoundChoice
		audio  []byte
		target string
	}{
		{kind: profile.SoundKindMessage, next: &next.Message, before: current.Message},
		{kind: profile.SoundKindCall, next: &next.Call, before: current.Call},
	}
	for i := range changes {
		change := &changes[i]
		choice := change.next
		if choice.Selection != 0 {
			pick := s.picks[change.kind]
			if pick.id != choice.Selection {
				return current, errors.New("pilihan audio sudah berubah, pilih kembali berkasnya")
			}
			raw, mime, err := readSoundFile(pick.path)
			if err != nil {
				return current, err
			}
			choice.FileName, choice.MimeType = filepath.Base(pick.path), mime
			change.audio = raw
			ext := strings.ToLower(filepath.Ext(pick.path))
			if ext == "" {
				ext = ".bin"
			}
			change.target = change.kind + ext
		} else if choice.FileName != "" {
			choice.FileName, choice.MimeType = change.before.FileName, change.before.MimeType
			if choice.Mode == profile.SoundModeCustom && s.customFilePathLocked(change.kind, choice.FileName) == "" {
				return current, errors.New("berkas audio kustom belum tersedia")
			}
		} else {
			choice.MimeType = ""
		}
	}
	normalized, err := profile.NormalizeNotificationSoundSettings(next)
	if err != nil {
		return current, err
	}
	for _, change := range changes {
		if change.target == "" {
			continue
		}
		if err := os.MkdirAll(s.dir, 0o700); err != nil {
			return current, err
		}
		if err := writeFileAtomic(filepath.Join(s.dir, change.target), change.audio); err != nil {
			return current, err
		}
	}
	if err := s.saveLocked(normalized); err != nil {
		return current, err
	}
	for _, change := range changes {
		if change.target != "" || (change.before.FileName != "" && change.next.FileName == "") {
			delete(s.picks, change.kind)
			if err := s.removeKindFilesLocked(change.kind, change.target); err != nil {
				return normalized, err
			}
		}
	}
	return normalized, nil
}

func readSoundFile(srcPath string) ([]byte, string, error) {
	info, err := os.Stat(srcPath)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > profile.MaxNotificationSoundBytes {
		return nil, "", errors.New("pilih berkas audio tidak kosong, maksimal 7 MB")
	}
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, "", err
	}
	if len(raw) > profile.MaxNotificationSoundBytes {
		return nil, "", errors.New("ukuran berkas audio melebihi batas 7 MB")
	}
	mime, ok := profile.SoundMimeTypeForExt(filepath.Ext(srcPath))
	if !ok {
		mime = http.DetectContentType(raw)
		if mime == "application/ogg" {
			mime = "audio/ogg"
		} else if !strings.HasPrefix(mime, "audio/") {
			return nil, "", errors.New("format audio harus MP3, WAV, OGG, OPUS, M4A, AAC, FLAC, atau WEBM")
		}
	}
	return raw, mime, nil
}

func (s *notificationSoundStore) pickFile(kind, path string) (profile.NotificationSoundChoice, error) {
	_, mime, err := readSoundFile(path)
	if err != nil {
		return profile.NotificationSoundChoice{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.picks == nil {
		s.picks = make(map[string]soundPick)
	}
	s.sequence++
	s.picks[kind] = soundPick{path: path, id: s.sequence}
	return profile.NotificationSoundChoice{
		Mode: profile.SoundModeCustom, FileName: filepath.Base(path), MimeType: mime, Selection: s.sequence,
	}, nil
}

func (s *notificationSoundStore) customDataURL(kind string, selection int) (string, error) {
	if !profile.ValidSoundKind(kind) {
		return "", errors.New("jenis suara notifikasi tidak valid")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if selection != 0 {
		pick := s.picks[kind]
		if pick.id != selection {
			return "", errors.New("pilihan audio sudah berubah")
		}
		raw, mime, err := readSoundFile(pick.path)
		if err != nil {
			return "", err
		}
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
	}
	settings, _ := s.ensureLoadedLocked()
	choice := settings.Message
	if kind == profile.SoundKindCall {
		choice = settings.Call
	}
	if choice.FileName == "" || choice.MimeType == "" {
		return "", nil
	}
	path := s.customFilePathLocked(kind, choice.FileName)
	if path == "" {
		return "", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(raw) > profile.MaxNotificationSoundBytes {
		return "", errors.New("berkas audio melebihi batas 7 MB")
	}
	return "data:" + choice.MimeType + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

func (s *notificationSoundStore) payload() profile.NotificationSoundsPayload {
	s.mu.Lock()
	defer s.mu.Unlock()
	settings, _ := s.ensureLoadedLocked()

	build := func(kind string, choice profile.NotificationSoundChoice) profile.NotificationSoundChannel {
		ch := profile.NotificationSoundChannel{
			Mode:   choice.Mode,
			Preset: choice.Preset,
			Volume: choice.Volume,
		}
		if choice.Mode == profile.SoundModeCustom {
			if path := s.customFilePathLocked(kind, choice.FileName); path != "" {
				if raw, err := os.ReadFile(path); err == nil && len(raw) <= profile.MaxNotificationSoundBytes {
					ch.DataURL = "data:" + choice.MimeType + ";base64," + base64.StdEncoding.EncodeToString(raw)
					return ch
				}
			}
			ch.Mode = profile.SoundModeDefault
		}
		return ch
	}

	return profile.NotificationSoundsPayload{
		Message: build(profile.SoundKindMessage, settings.Message),
		Call:    build(profile.SoundKindCall, settings.Call),
		Volumes: settings.Volumes,
	}
}

func (w *Workspace) soundStore(id string) (*notificationSoundStore, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	store := w.sounds[id]
	if store == nil {
		return nil, errors.New("profil tidak ditemukan")
	}
	return store, nil
}

// GetNotificationSounds returns one profile's message, call and playback settings.
func (w *Workspace) GetNotificationSounds(id string) (profile.NotificationSoundSettings, error) {
	store, err := w.soundStore(id)
	if err != nil {
		return profile.NotificationSoundSettings{}, err
	}
	return store.get()
}

// ChooseNotificationSound stages a choice for preview without changing playback.
func (w *Workspace) ChooseNotificationSound(id, kind string) (profile.NotificationSoundChoice, error) {
	if !profile.ValidSoundKind(kind) {
		return profile.NotificationSoundChoice{}, errors.New("jenis suara notifikasi tidak valid")
	}
	store, err := w.soundStore(id)
	if err != nil {
		return profile.NotificationSoundChoice{}, err
	}
	title := "Pilih suara notifikasi pesan masuk"
	if kind == profile.SoundKindCall {
		title = "Pilih nada dering telepon masuk"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      w.window,
		Title:       title,
		ButtonLabel: "Pilih Audio",
		Filters: []mygo.FileFilter{
			{Name: "Audio (*.mp3, *.wav, *.ogg, *.opus, *.m4a, *.aac, *.flac, *.webm)", Extensions: []string{"mp3", "wav", "ogg", "oga", "opus", "m4a", "mp4", "aac", "flac", "webm"}},
			{Name: "Semua Berkas (*.*)", Extensions: []string{"*"}},
		},
	})
	if err != nil || len(paths) == 0 {
		return profile.NotificationSoundChoice{}, err
	}
	return store.pickFile(kind, paths[0])
}

// NotificationSoundPreview reads the saved tone or an unapplied file choice.
func (w *Workspace) NotificationSoundPreview(id, kind string, selection int) (string, error) {
	store, err := w.soundStore(id)
	if err != nil {
		return "", err
	}
	return store.customDataURL(kind, selection)
}

// SetNotificationSounds commits the draft only when the user presses Apply.
func (w *Workspace) SetNotificationSounds(id string, settings profile.NotificationSoundSettings) (profile.NotificationSoundSettings, error) {
	w.mu.Lock()
	store := w.sounds[id]
	if store == nil {
		w.mu.Unlock()
		return profile.NotificationSoundSettings{}, errors.New("profil tidak ditemukan")
	}
	saved, err := store.set(settings)
	p := w.processes[id]
	w.mu.Unlock()
	if err != nil {
		return profile.NotificationSoundSettings{}, err
	}
	if w.window != nil && !w.window.IsDestroyed() {
		_ = NotificationSoundsChanged.Emit(w.window, NotificationSoundUpdate{ProfileID: id, Settings: saved})
	}
	if p != nil {
		payload := store.payload()
		err = w.sendCommand(p, profile.Command{Action: "sounds", Sounds: &payload})
	}
	return saved, err
}
