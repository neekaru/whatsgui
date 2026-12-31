package workspace

import "testing"

func TestWhatsAppDeepLink(t *testing.T) {
	cases := map[string]string{
		"whatsapp://send?phone=628123&text=hi":       "https://web.whatsapp.com/send?phone=628123&text=hi",
		"https://wa.me/628123?text=halo":             "https://web.whatsapp.com/send?phone=628123&text=halo",
		"https://api.whatsapp.com/send?phone=628123": "https://web.whatsapp.com/send?phone=628123",
		"https://example.com/x":                      "",
		"whatsapp://status":                          "",
		"whatsgui://send?phone=628123":               "https://web.whatsapp.com/send?phone=628123",
		"":                                           "",
	}
	for raw, want := range cases {
		if got := whatsappDeepLink(raw); got != want {
			t.Errorf("whatsappDeepLink(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := firstDeepLink([]string{"app.exe", "--x", "https://wa.me/628999"}); got != "https://web.whatsapp.com/send?phone=628999" {
		t.Errorf("firstDeepLink = %q", got)
	}
	if got := protocolCommand(`C:\Program Files\whatsgui.exe`); got != `"C:\Program Files\whatsgui.exe" "%1"` {
		t.Errorf("protocolCommand = %q", got)
	}
}
