package workspace

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchGitHubReleasesAndChangelog(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(`[
					{"tag_name": "v0.5.0-beta.1", "body": "prerelease", "prerelease": true, "assets": []},
					{"tag_name": "v0.4.0", "body": "draft", "draft": true, "assets": []},
					{"tag_name": "v0.3.0", "body": "Perbaikan besar", "published_at": "2026-12-20T10:00:00Z", "html_url": "https://github.com/neekaru/whatsgui/releases/tag/v0.3.0", "assets": [
						{"name": "whatsgui-windows-amd64.zip", "browser_download_url": "https://example.com/app.zip"},
						{"name": "whatsgui-setup-0.3.0-amd64.exe", "browser_download_url": "https://example.com/setup-amd64.exe"}
					]},
					{"tag_name": "v0.2.0", "body": "Fitur baru", "published_at": "2026-12-10T10:00:00Z", "assets": []},
					{"tag_name": "v0.1.5", "body": "Perbaikan kecil", "published_at": "2026-12-05T10:00:00Z", "assets": []},
					{"tag_name": "v0.1.1", "body": "versi berjalan", "published_at": "2026-12-01T10:00:00Z", "assets": []}
				]`)),
			}, nil
		}),
	}

	rels, err := fetchGitHubReleases(context.Background(), client, githubReleasesURL)
	if err != nil {
		t.Fatalf("fetchGitHubReleases: %v", err)
	}
	rel, notes, available := pickGitHubUpdate(rels, "0.1.1")
	if !available {
		t.Fatal("expected an available update")
	}
	if strings.TrimPrefix(rel.TagName, "v") != "0.3.0" {
		t.Fatalf("latest = %q, want 0.3.0", rel.TagName)
	}
	name, url := pickReleaseAsset(rel.Assets, "amd64")
	if name != "whatsgui-setup-0.3.0-amd64.exe" || url != "https://example.com/setup-amd64.exe" {
		t.Fatalf("picked = (%q, %q)", name, url)
	}
	i3 := strings.Index(notes, "## 0.3.0")
	i2 := strings.Index(notes, "## 0.2.0")
	i15 := strings.Index(notes, "## 0.1.5")
	if i3 < 0 || i2 < 0 || i15 < 0 || !(i3 < i2 && i2 < i15) {
		t.Fatalf("changelog order/content wrong:\n%s", notes)
	}
	for _, excluded := range []string{"prerelease", "draft", "## 0.1.1", "versi berjalan"} {
		if strings.Contains(notes, excluded) {
			t.Fatalf("changelog should not contain %q:\n%s", excluded, notes)
		}
	}

	partial := changelogSince(rels, "0.1.5", "0.2.0")
	if !strings.Contains(partial, "## 0.2.0") || strings.Contains(partial, "## 0.3.0") || strings.Contains(partial, "## 0.1.5") {
		t.Fatalf("changelogSince limited to 0.2.0 wrong:\n%s", partial)
	}
	if _, _, available := pickGitHubUpdate(rels, "0.3.0"); available {
		t.Fatal("current version must not report an update")
	}
	if _, _, available := pickGitHubUpdate(nil, "0.1.1"); available {
		t.Fatal("empty release list must not report an update")
	}
}
