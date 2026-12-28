package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		{[]string{"button", "https://example.com/", "--text", "Salir <ya>"}, 0, `>Salir &lt;ya&gt;</a>`},
		{[]string{"scan"}, 2, "give one address"},
		{[]string{"scan", "localhost:1", "--skip", "("}, 2, "missing closing"},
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

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"localhost:3000/x": "http://localhost:3000/x", "127.0.0.1:80": "http://127.0.0.1:80",
		"app.localhost": "http://app.localhost", "staging.example.org": "https://staging.example.org",
		"http://example.org": "http://example.org",
	} {
		if got, ok := address([]string{in}, io.Discard); !ok || got != want {
			t.Errorf("%s became %s, want %s", in, got, want)
		}
	}
}

// The files other people see: a report to send on, and the summary of a GitHub
// Actions run.
func TestReportsForOthers(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	dir := t.TempDir()
	html, summary := filepath.Join(dir, "r.html"), filepath.Join(dir, "summary.md")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	var out, errw strings.Builder
	if code := run([]string{"check", s.Sites[0].URL, "--html", html, "--allow", "history, keyboard"}, &out, &errw); code != 1 {
		t.Fatalf("exited %d: %s", code, errw.String())
	}
	if code := run([]string{"scan", s.Sites[0].URL}, &out, &errw); code != 0 {
		t.Fatalf("scan exited %d: %s", code, errw.String())
	}
	page, _ := os.ReadFile(html)
	if n := strings.Count(string(page), "data:image/jpeg;base64,"); n != 4 {
		t.Errorf("%d pictures in the report", n)
	}
	md, _ := os.ReadFile(summary)
	if !strings.Contains(string(md), "| allowed | history |") || !strings.Contains(string(md), "on every page") {
		t.Errorf("summary:\n%s", md)
	}
	if !strings.Contains(errw.String(), "::error title=Quick exit (back)::") || strings.Contains(errw.String(), "(history)") {
		t.Errorf("annotations:\n%s", errw.String())
	}
	if !strings.Contains(out.String(), "(allowed)") || !strings.Contains(out.String(), "The button is on every page. 3 pages looked at.") {
		t.Errorf("printed:\n%s", out.String())
	}
}

// The printed button has to work pasted straight into a page, which is not how
// the demo site loads it.
func TestPrintedButton(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	var snippet, errw strings.Builder
	if code := run([]string{"button", "https://example.com/"}, &snippet, &errw); code != 0 {
		t.Fatal(errw.String())
	}
	next := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "weather") }))
	defer next.Close()
	// The button only takes https addresses, and this one has to stay offline.
	paste := strings.Replace(snippet.String(), "https://example.com/", strings.Replace(next.URL, "127.0.0.1", "localhost", 1), 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<!doctype html><meta name="viewport" content="width=device-width"><title>Help</title><body>`+paste+
			`<h1>Help</h1><p>Use a private window, or clear your history.</p>`)
	}))
	defer srv.Close()
	var out strings.Builder
	if code := run([]string{"check", srv.URL, "--strict"}, &out, &errw); code != 0 || strings.Contains(out.String(), "no keyboard shortcut") {
		t.Errorf("exited %d:\n%s%s", code, out.String(), errw.String())
	}
}
