package audit

import (
	"net"
	"net/url"
	"sort"
	"strings"
)

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// siteOf reduces a host to the part one organisation registers. It is a
// shorthand for the public suffix list that handles example.com and
// example.org.uk, which is enough to tell "ours" from "theirs".
func siteOf(host string) string {
	if net.ParseIP(host) != nil {
		return host
	}
	parts := strings.Split(host, ".")
	n := 2
	if len(parts) >= 3 && len(parts[len(parts)-1]) == 2 {
		switch parts[len(parts)-2] {
		case "co", "com", "org", "net", "gov", "ac", "edu", "govt", "nhs", "police":
			n = 3
		}
	}
	if len(parts) <= n {
		return host
	}
	return strings.Join(parts[len(parts)-n:], ".")
}

func sameSite(a, b string) bool { return a != "" && siteOf(a) == siteOf(b) }

// trackers are hosts whose business is recognising a visitor somewhere else
// later, which is how an advert for a shelter ends up on a shared computer.
var trackers = []string{
	"google-analytics.com", "googletagmanager.com", "doubleclick.net", "googlesyndication.com",
	"googleadservices.com", "facebook.com", "facebook.net", "connect.facebook.net", "bing.com",
	"clarity.ms", "hotjar.com", "tiktok.com", "linkedin.com", "licdn.com", "twitter.com", "x.com",
	"ads-twitter.com", "pinterest.com", "pinimg.com", "snapchat.com", "sc-static.net", "criteo.com",
	"criteo.net", "taboola.com", "outbrain.com", "adsrvr.org", "adnxs.com", "amazon-adsystem.com",
	"hubspot.com", "hs-analytics.net", "segment.com", "segment.io", "mixpanel.com", "fullstory.com",
	"quantserve.com", "scorecardresearch.com", "yandex.ru",
}

func isTracker(host string) bool {
	for _, t := range trackers {
		if host == t || strings.HasSuffix(host, "."+t) {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
