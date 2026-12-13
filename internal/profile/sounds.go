package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// Notification sound target channels and modes.
const (
	SoundKindMessage = "message"
	SoundKindCall    = "call"

	SoundModeDefault = "default"
	SoundModePreset  = "preset"
	SoundModeCustom  = "custom"
	SoundModeMute    = "mute"

	// MaxNotificationSoundBytes caps custom audio files (7 MiB) so base64 IPC payloads
	// stay comfortably inside the 32 MiB profile pipe scanner limit.
	MaxNotificationSoundBytes = 7 << 20
)

var (
	MessageSoundPresets = []string{"chime", "crystal", "pop", "bell"}
	CallSoundPresets    = []string{"classic", "marimba", "pulse", "gentle"}
)

var allowedSoundMimeTypes = map[string]string{
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".ogg":  "audio/ogg",
	".oga":  "audio/ogg",
	".opus": "audio/ogg",
	".m4a":  "audio/mp4",
	".mp4":  "audio/mp4",
	".aac":  "audio/aac",
	".flac": "audio/flac",
	".webm": "audio/webm",
}

// NotificationSoundChoice configures the sound used for either incoming
// messages or incoming calls.
type NotificationSoundChoice struct {
	Mode     string `json:"mode"`
	Preset   string `json:"preset,omitempty"`
	FileName string `json:"fileName,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Volume   int    `json:"volume"`
	// Selection identifies an unapplied native file choice. Normalization drops it.
	Selection int `json:"selection,omitempty"`
}

// DefaultVolume is the playback volume (percent) used when a key has no value.
const DefaultVolume = 100

// NotificationSoundSettings stores one profile's notification audio choices.
type NotificationSoundSettings struct {
	Message NotificationSoundChoice `json:"message"`
	Call    NotificationSoundChoice `json:"call"`
	// Volumes holds the playback volume (percent, 0 = mute) of each in-page
	// audio source. It shares the profile's persisted audio settings file
	// with the notification sounds. A new volume is one default in
	// DefaultVolumes, one target in the preload `volumes` section, and one row in
	// VolumeSettings.svelte.
	Volumes map[string]int `json:"volumes"`
	// StickerVolume is the pre-Volumes key. It is migrated into Volumes on load
	// and never written again.
	StickerVolume int `json:"stickerVolume,omitempty"`
}

// NotificationSoundChannel is the runtime audio payload sent to profile workers.
type NotificationSoundChannel struct {
	Mode      string `json:"mode"`
	Preset    string `json:"preset,omitempty"`
	DataURL   string `json:"dataUrl,omitempty"`
	CustomKey string `json:"customKey,omitempty"`
	Volume    int    `json:"volume"`
}

// NotificationSoundsPayload carries resolved sound sources into WhatsApp pages.
type NotificationSoundsPayload struct {
	Message NotificationSoundChannel `json:"message"`
	Call    NotificationSoundChannel `json:"call"`
	Volumes map[string]int           `json:"volumes"`
}

func DefaultNotificationSoundChoice(kind string) NotificationSoundChoice {
	preset := MessageSoundPresets[0]
	if kind == SoundKindCall {
		preset = CallSoundPresets[0]
	}
	return NotificationSoundChoice{
		Mode:   SoundModeDefault,
		Preset: preset,
		Volume: 100,
	}
}

func DefaultNotificationSoundSettings() NotificationSoundSettings {
	return NotificationSoundSettings{
		Message: DefaultNotificationSoundChoice(SoundKindMessage),
		Call:    DefaultNotificationSoundChoice(SoundKindCall),
		Volumes: DefaultVolumes(),
	}
}

// DefaultVolumes is the playback volume of every controlled source.
func DefaultVolumes() map[string]int {
	return map[string]int{"sticker": DefaultVolume}
}

// NormalizeVolumes clamps every volume to 0-100 and fills in the defaults, so a
// key added to the UI survives a save/load round trip.
func NormalizeVolumes(in map[string]int) map[string]int {
	out := DefaultVolumes()
	for key, value := range in {
		out[key] = min(DefaultVolume, max(0, value))
	}
	return out
}

func SoundMimeTypeForExt(ext string) (string, bool) {
	mime, ok := allowedSoundMimeTypes[strings.ToLower(strings.TrimSpace(ext))]
	return mime, ok
}

func ValidSoundKind(kind string) bool {
	return kind == SoundKindMessage || kind == SoundKindCall
}

func normalizeSoundChoice(kind string, choice NotificationSoundChoice) (NotificationSoundChoice, error) {
	presets := MessageSoundPresets
	if kind == SoundKindCall {
		presets = CallSoundPresets
	}
	mode := strings.ToLower(strings.TrimSpace(choice.Mode))
	if mode == "" {
		mode = SoundModeDefault
	}
	switch mode {
	case SoundModeDefault, SoundModePreset, SoundModeCustom, SoundModeMute:
	default:
		return NotificationSoundChoice{}, errors.New("mode suara notifikasi tidak valid")
	}

	preset := strings.ToLower(strings.TrimSpace(choice.Preset))
	if preset == "" {
		preset = presets[0]
	} else if !slices.Contains(presets, preset) {
		return NotificationSoundChoice{}, errors.New("preset suara notifikasi tidak dikenal")
	}

	volume := choice.Volume
	if volume <= 0 {
		volume = 100
	} else if volume > 100 {
		volume = 100
	}

	fileName := strings.TrimSpace(filepath.Base(choice.FileName))
	if fileName == "." || fileName == ".." || strings.ContainsRune(fileName, 0) {
		fileName = ""
	}
	mimeType := strings.TrimSpace(choice.MimeType)
	if mode == SoundModeCustom && (fileName == "" || mimeType == "") {
		return NotificationSoundChoice{}, errors.New("berkas audio kustom belum dipilih")
	}

	return NotificationSoundChoice{
		Mode:     mode,
		Preset:   preset,
		FileName: fileName,
		MimeType: mimeType,
		Volume:   volume,
	}, nil
}

// NormalizeNotificationSoundSettings validates and fills defaults for sound settings.
func NormalizeNotificationSoundSettings(settings NotificationSoundSettings) (NotificationSoundSettings, error) {
	msg, err := normalizeSoundChoice(SoundKindMessage, settings.Message)
	if err != nil {
		return NotificationSoundSettings{}, err
	}
	call, err := normalizeSoundChoice(SoundKindCall, settings.Call)
	if err != nil {
		return NotificationSoundSettings{}, err
	}
	volumes := settings.Volumes
	if len(volumes) == 0 && settings.StickerVolume > 0 {
		// Pre-Volumes file: its single sticker volume becomes the "sticker" key.
		volumes = map[string]int{"sticker": settings.StickerVolume}
	}
	return NotificationSoundSettings{Message: msg, Call: call, Volumes: NormalizeVolumes(volumes)}, nil
}

// ForPage returns a lightweight copy without inline DataURL blobs so preload
// and EvalContext calls stay tiny; custom audio is fetched via ProfileBridge.
func (p NotificationSoundsPayload) ForPage() NotificationSoundsPayload {
	strip := func(ch NotificationSoundChannel) NotificationSoundChannel {
		if ch.Mode == SoundModeCustom && ch.DataURL != "" && ch.CustomKey == "" {
			sum := sha256.Sum256([]byte(ch.DataURL))
			ch.CustomKey = hex.EncodeToString(sum[:8])
		}
		ch.DataURL = ""
		return ch
	}
	return NotificationSoundsPayload{
		Message: strip(p.Message),
		Call:    strip(p.Call),
		Volumes: p.Volumes,
	}
}

// DataForKind returns the stored DataURL for the requested sound channel.
func (p NotificationSoundsPayload) DataForKind(kind string) string {
	switch kind {
	case SoundKindMessage:
		return p.Message.DataURL
	case SoundKindCall:
		return p.Call.DataURL
	default:
		return ""
	}
}
