package workspace

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestBrowserArguments(t *testing.T) {
	base := browserArguments(FeatureSettings{})
	if !strings.Contains(base, "--autoplay-policy=no-user-gesture-required") || strings.Contains(base, "--disable-gpu") {
		t.Fatalf("base args = %q", base)
	}
	full := browserArguments(FeatureSettings{DisableGpu: true, ProcessPerSite: true, Proxy: "socks5://127.0.0.1:1080"})
	if !strings.Contains(full, "--disable-gpu") || !strings.Contains(full, "--process-per-site") || !strings.Contains(full, "--proxy-server=socks5://127.0.0.1:1080") {
		t.Fatalf("full args = %q", full)
	}
}

func TestValidProxy(t *testing.T) {
	for raw, ok := range map[string]bool{
		"127.0.0.1:8080":          true,
		"http://proxy.local:3128": true,
		"socks5://127.0.0.1:1080": true,
		"https://proxy:443":       true,
		"":                        false,
		"not a proxy":             false,
		"ftp://host:21":           false,
		"host":                    false,
	} {
		if got := validProxy(raw); got != ok {
			t.Errorf("validProxy(%q) = %v, want %v", raw, got, ok)
		}
	}
}

func TestTrayIconWithBadgeDrawsDot(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := range src.Pix {
		src.Pix[i] = 0x80
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	plain, err := trayIconWithBadge(buf.Bytes(), false)
	if err != nil || !bytes.Equal(plain, buf.Bytes()) {
		t.Fatalf("badge off changed the icon: %v", err)
	}
	withBadge, err := trayIconWithBadge(buf.Bytes(), true)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(withBadge))
	if err != nil {
		t.Fatal(err)
	}
	got := color.NRGBAModel.Convert(img.At(52, 52)).(color.NRGBA)
	if got.R < 200 || got.G > 100 {
		t.Fatalf("bottom-right pixel = %+v, want red dot", got)
	}
}
