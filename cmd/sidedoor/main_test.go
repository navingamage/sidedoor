package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/navingamage/sidedoor/internal/audit"
	"github.com/navingamage/sidedoor/internal/chrome"
	"github.com/navingamage/sidedoor/internal/demo"
)

func TestArguments(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "sidedoor check"},
		{[]string{"help"}, 0, "Exit status"},
		{[]string{"nonsense"}, 2, "unknown command"},
		{[]string{"check"}, 2, "give one address"},
		{[]string{"button", "http://example.com"}, 2, "https://"},
		{[]string{"button", `https://example.com/"><script>`}, 2, "https://"},
		{[]string{"button", "https://example.com/weather"}, 0, `href="https://example.com/weather"`},
	} {
		var out, errw strings.Builder
		if code := run(c.args, &out, &errw); code != c.code {
			t.Errorf("%v exited %d, want %d", c.args, code, c.code)
		}
		if !strings.Contains(out.String()+errw.String(), c.want) {
			t.Errorf("%v did not print %q", c.args, c.want)
		}
	}
}

// Flags after the address have to work, and the exit status has to be usable
// from CI.
func TestCheckExitStatus(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, site := range s.Sites {
		want, ok := map[string]int{"leaky": 1, "safe": 0}[site.Name]
		if !ok {
			continue
		}
		t.Run(site.Name, func(t *testing.T) {
			t.Parallel()
			var out, errw strings.Builder
			if code := run([]string{"check", site.URL, "--json", "--strict"}, &out, &errw); code != want {
				t.Errorf("exited %d, want %d: %s", code, want, errw.String())
			}
			var r audit.Report
			if err := json.Unmarshal([]byte(out.String()), &r); err != nil || r.Control == nil {
				t.Errorf("bad JSON: %v\n%s", err, out.String())
			}
		})
	}
}
