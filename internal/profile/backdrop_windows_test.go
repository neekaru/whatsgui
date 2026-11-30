package profile

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func encodePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestBackdropShrinksCapture(t *testing.T) {
	capture := encodePNG(t, 1920, 1200)
	backdrop, err := backdropJPEG(capture)
	if err != nil {
		t.Fatal(err)
	}
	if len(backdrop) > maxBackdropBytes {
		t.Fatalf("backdrop %d bytes exceeds the dialog budget", len(backdrop))
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(backdrop))
	if err != nil {
		t.Fatal(err)
	}
	if config.Width != 960 || config.Height != 600 {
		t.Fatalf("backdrop %dx%d, want 960x600 scaled from 1920x1200", config.Width, config.Height)
	}
}

func TestBackdropKeepsSmallCapture(t *testing.T) {
	backdrop, err := backdropJPEG(encodePNG(t, 400, 300))
	if err != nil {
		t.Fatal(err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(backdrop))
	if err != nil {
		t.Fatal(err)
	}
	if config.Width != 400 || config.Height != 300 {
		t.Fatalf("small capture was resized to %dx%d", config.Width, config.Height)
	}
}

func TestBackdropRejectsNonImage(t *testing.T) {
	if _, err := backdropJPEG([]byte("not a PNG")); err == nil {
		t.Fatal("non-image capture accepted")
	}
}

// A snapshot reply must survive the same pipe the workspace scans.
func TestSnapshotReplyFitsProfilePipe(t *testing.T) {
	var pipe bytes.Buffer
	conn := newConnection(strings.NewReader(""), &pipe)
	backdrop, err := backdropJPEG(encodePNG(t, 1920, 1200))
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.send(Message{Kind: "snapshot", ID: "abc", Image: backdrop}); err != nil {
		t.Fatal(err)
	}
	if pipe.Len() > MaxLineBytes {
		t.Fatalf("snapshot line %d bytes exceeds MaxLineBytes", pipe.Len())
	}
	var msg Message
	if err := json.Unmarshal(bytes.TrimSpace(pipe.Bytes()), &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Kind != "snapshot" || msg.ID != "abc" || len(msg.Image) == 0 {
		t.Fatalf("snapshot reply lost in transport: %+v", msg)
	}
}
