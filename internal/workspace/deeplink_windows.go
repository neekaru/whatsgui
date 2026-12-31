package workspace

import (
	"errors"
	"net/url"
	"strings"
)

// whatsappDeepLink converts a supported WhatsApp deep link into a
// web.whatsapp.com URL. Unsupported links return "".
func whatsappDeepLink(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	var target string
	switch {
	case scheme == "whatsapp" || scheme == "whatsgui":
		action := host
		if action == "" {
			action = strings.ToLower(strings.TrimPrefix(u.Path, "/"))
		}
		if action != "send" {
			return ""
		}
		target = "https://web.whatsapp.com/send"
		if u.RawQuery != "" {
			target += "?" + u.RawQuery
		}
	case scheme == "https" && (host == "wa.me" || host == "www.wa.me"):
		number := strings.Trim(strings.TrimPrefix(u.Path, "/"), "/")
		query := u.Query()
		target = "https://web.whatsapp.com/send?phone=" + url.QueryEscape(number)
		if text := query.Get("text"); text != "" {
			target += "&text=" + url.QueryEscape(text)
		}
	case scheme == "https" && (host == "api.whatsapp.com" || host == "www.api.whatsapp.com") && strings.HasPrefix(u.Path, "/send"):
		target = "https://web.whatsapp.com/send"
		if u.RawQuery != "" {
			target += "?" + u.RawQuery
		}
	default:
		return ""
	}
	parsed, err := url.Parse(target)
	if err != nil || parsed.Hostname() != "web.whatsapp.com" {
		return ""
	}
	return parsed.String()
}

// firstDeepLink returns the first supported deep link among command line args.
func firstDeepLink(args []string) string {
	for _, arg := range args {
		if link := whatsappDeepLink(arg); link != "" {
			return link
		}
	}
	return ""
}

// OpenDeepLink routes a whatsapp://, wa.me or api.whatsapp.com link to the
// active profile's page.
func (w *Workspace) OpenDeepLink(raw string) error {
	link := whatsappDeepLink(raw)
	if link == "" {
		return errors.New("tautan WhatsApp tidak valid")
	}
	return w.navigateActiveProfile(link)
}

func (w *Workspace) navigateActiveProfile(link string) error {
	w.mu.Lock()
	id := w.data.ActiveID
	if id == "" {
		w.mu.Unlock()
		return errors.New("tidak ada tab aktif")
	}
	if err := w.start(id); err != nil {
		w.mu.Unlock()
		return err
	}
	w.mu.Unlock()
	return w.RouteActiveURL(link)
}
