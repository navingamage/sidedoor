package audit

import "testing"

func TestSiteOf(t *testing.T) {
	for host, want := range map[string]string{
		"www.example.org":         "example.org",
		"example.org":             "example.org",
		"help.refuge.org.uk":      "refuge.org.uk",
		"refuge.org.uk":           "refuge.org.uk",
		"a.b.shelter.ca":          "shelter.ca",
		"127.0.0.1":               "127.0.0.1",
		"localhost":               "localhost",
		"www.police.govt.nz":      "police.govt.nz",
		"services.example.com.au": "example.com.au",
	} {
		if got := siteOf(host); got != want {
			t.Errorf("siteOf(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestAdvice(t *testing.T) {
	for text, want := range map[string]bool{
		"Learn how to clear your browser history": true,
		"Open this page in a private window":      true,
		"Deleting your browsing history":          true,
		"The history of our charity":              false,
		"We keep your details private":            false,
	} {
		if got := advice.MatchString(text); got != want {
			t.Errorf("advice(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestIsTracker(t *testing.T) {
	if !isTracker("www.google-analytics.com") || isTracker("notfacebook.com") || isTracker("fonts.example.org") {
		t.Error("tracker matching is wrong")
	}
}
