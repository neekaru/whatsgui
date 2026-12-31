package profile

import "testing"

func TestStripTrackingParams(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{
			"https://example.com/page?utm_source=wa&utm_medium=chat&id=7&fbclid=abc#top",
			"https://example.com/page?id=7#top",
		},
		{
			"https://example.com/page?UTM_Campaign=x&gclid=1&q=hello+world",
			"https://example.com/page?q=hello+world",
		},
		{"https://example.com/page?ref=share&id=1", "https://example.com/page?ref=share&id=1"},
		{"https://example.com/page", "https://example.com/page"},
		{"not a url", "not a url"},
		{"mailto:a@example.com?utm_source=x", "mailto:a@example.com?utm_source=x"},
	}
	for _, tc := range cases {
		if got := StripTrackingParams(tc.in); got != tc.want {
			t.Errorf("StripTrackingParams(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
