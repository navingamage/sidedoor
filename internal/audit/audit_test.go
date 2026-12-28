package audit_test

import (
	"testing"

	"github.com/navingamage/sidedoor/internal/audit"
	"github.com/navingamage/sidedoor/internal/chrome"
	"github.com/navingamage/sidedoor/internal/demo"
)

// The demos are the specification: every finding here is something Chrome did.
func TestDemos(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	want := map[string]map[string]audit.Level{
		"leaky": {
			"button": audit.Pass, "leaves": audit.Pass, "back": audit.Fail, "slow": audit.Fail, "reach": audit.Fail,
			"storage": audit.Warn, "referrer": audit.Warn, "script": audit.Warn, "trackers": audit.Note,
			"keyboard": audit.Note, "history": audit.Warn,
		},
		"newtab": {"script": audit.Pass, "button": audit.Pass, "leaves": audit.Fail, "storage": audit.Pass, "trackers": audit.Pass, "reach": audit.Pass, "history": audit.Warn},
		// One replaced entry is not enough when three pages were read.
		"covered": {"leaves": audit.Pass, "back": audit.Fail, "slow": audit.Warn, "reach": audit.Pass, "script": audit.Pass},
		"safe": {
			"button": audit.Pass, "leaves": audit.Pass, "back": audit.Pass, "slow": audit.Pass, "reach": audit.Pass,
			"storage": audit.Pass, "referrer": audit.Pass, "script": audit.Pass, "trackers": audit.Pass,
			"keyboard": audit.Pass, "history": audit.Note,
		},
	}
	for _, site := range s.Sites {
		t.Run(site.Name, func(t *testing.T) {
			t.Parallel()
			r, err := audit.Run(audit.Options{URL: site.URL, Pages: 3})
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Pages) != 3 {
				t.Errorf("visited %v, want three pages", r.Pages)
			}
			got := map[string]audit.Level{}
			for _, f := range r.Findings {
				got[f.Check] = f.Level
			}
			for check, level := range want[site.Name] {
				if got[check] != level {
					t.Errorf("%s = %q, want %q", check, got[check], level)
				}
			}
			if t.Failed() {
				for _, f := range r.Findings {
					t.Logf("%-8s %-5s %s %q", f.Check, f.Level, f.Summary, f.Evidence)
				}
			}
		})
	}
}
