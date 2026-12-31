package profile

import (
	"net/url"
	"strings"
)

// trackingParams are query parameters that only identify where a link was
// shared from. They are dropped before a link is handed to the browser.
var trackingParams = map[string]bool{
	"fbclid":  true,
	"gclid":   true,
	"dclid":   true,
	"gbraid":  true,
	"wbraid":  true,
	"msclkid": true,
	"yclid":   true,
	"igshid":  true,
	"mc_cid":  true,
	"mc_eid":  true,
	"twclid":  true,
	"ttclid":  true,
}

// StripTrackingParams removes utm_* and well-known click identifiers from an
// http(s) URL. Other values are returned untouched, including URLs that fail
// to parse.
func StripTrackingParams(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return raw
	}
	query := u.Query()
	changed := false
	for key := range query {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "utm_") || trackingParams[lower] {
			query.Del(key)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	u.RawQuery = query.Encode()
	return u.String()
}
