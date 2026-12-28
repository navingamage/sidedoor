package audit_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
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
			"keyboard": audit.Note, "history": audit.Warn, "asks": "", "focus": audit.Pass,
		},
		"newtab": {"script": audit.Pass, "button": audit.Pass, "leaves": audit.Fail, "storage": audit.Pass, "trackers": audit.Pass, "reach": audit.Pass, "history": audit.Warn},
		// One replaced entry is not enough when three pages were read.
		"covered": {"asks": audit.Fail, "size": audit.Pass, "leaves": audit.Pass, "back": audit.Fail, "slow": audit.Warn, "reach": audit.Pass, "script": audit.Pass},
		"safe": {
			"button": audit.Pass, "leaves": audit.Pass, "back": audit.Pass, "slow": audit.Pass, "reach": audit.Pass,
			"storage": audit.Pass, "referrer": audit.Pass, "script": audit.Pass, "trackers": audit.Pass,
			"keyboard": audit.Pass, "history": audit.Note, "asks": audit.Pass, "focus": audit.Pass, "size": audit.Pass,
		},
	}
	for _, site := range s.Sites {
		t.Run(site.Name, func(t *testing.T) {
			t.Parallel()
			r, err := audit.Run(audit.Options{URL: site.URL, Pages: 3, Pictures: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Pages) != 3 {
				t.Errorf("visited %v, want three pages", r.Pages)
			}
			if n := len(r.Shots); n < 2 {
				t.Errorf("%d pictures were taken", n)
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

func serve(t *testing.T, pages map[string]string) string {
	t.Helper()
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, ".xml") {
			w.Header().Set("Content-Type", "application/xml")
		} else {
			w.Header().Set("Content-Type", "text/html")
			if c, err := r.Cookie("staff"); err != nil || c.Value != "yes" {
				body = "<p>Sign in first</p>"
			}
		}
		fmt.Fprint(w, strings.ReplaceAll(body, "HOST", "http://"+r.Host))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestScan(t *testing.T) {
	t.Parallel()
	const exit = `<a href="https://example.com/">Leave this site</a>`
	url := serve(t, map[string]string{
		"/":            exit + `<a href="/help">Help</a> <a href="/admin/x">Admin</a> <a href="https://example.org/away">Away</a>`,
		"/help":        `<title>Help</title>` + exit + `<a href="/help/deep">Deep</a><a href="/#top">Top</a>`,
		"/help/deep":   `<title>Deep</title><p>No way out</p>`,
		"/admin/x":     `<p>Staff only</p>`,
		"/only-mapped": `<title>Mapped</title><p>Nor here</p>`,
		"/sitemap.xml": `<urlset><url><loc>HOST/only-mapped</loc></url><url><loc>HOST/leaflet.pdf</loc></url></urlset>`,
	})
	o := audit.Options{URL: url, Cookies: []string{"staff=yes"}}
	c, err := audit.Scan(o, 50, regexp.MustCompile("/admin/"))
	if err != nil {
		t.Fatal(err)
	}
	var missing []string
	for _, p := range c.Missing() {
		missing = append(missing, p.Title)
	}
	sort.Strings(missing)
	if len(c.Pages) != 4 || strings.Join(missing, " ") != "Deep Mapped" {
		t.Errorf("looked at %+v, missing %v", c.Pages, missing)
	}
	if c, err = audit.Scan(o, 2, nil); err != nil || len(c.Pages) != 2 || c.Unseen == 0 {
		t.Errorf("a limit of two: %+v %v", c, err)
	}
}

// A button that is tiny, out of reach of the keyboard, and sends the visitor to
// an address that says where they came from.
func TestSmallThings(t *testing.T) {
	t.Parallel()
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "weather") }))
	t.Cleanup(dest.Close)
	to := strings.Replace(dest.URL, "127.0.0.1", "localhost", 1) + "/?from=127.0.0.1"
	url := serve(t, map[string]string{"/": `<meta name=viewport content="width=device-width"><h1>Ayuda</h1><p>Puedes borrar tu historial o abrir una ventana privada.</p>
<div style="position:fixed;top:4px;right:4px;font-size:10px" onclick="location.replace('` + to + `')" class="quick-exit">Salir ya</div>`})
	r, err := audit.Run(audit.Options{URL: url, Cookies: []string{"staff=yes"}, Allow: []string{"size"}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]audit.Finding{}
	for _, f := range r.Findings {
		got[f.Check] = f
	}
	if got["size"].Level != audit.Warn || !got["size"].Allowed || got["focus"].Level != audit.Warn || got["history"].Level != audit.Note {
		t.Errorf("%+v", got)
	}
	if !strings.Contains(got["referrer"].Summary, "name in it") {
		t.Errorf("referrer: %+v", got["referrer"])
	}
	if _, err := audit.Run(audit.Options{URL: url, Allow: []string{"sise"}}); err == nil {
		t.Error("a misspelt check was accepted")
	}
}
