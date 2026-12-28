// Command sidedoor checks whether a website's quick exit button really hides
// the visit.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/navingamage/sidedoor/internal/audit"
	"github.com/navingamage/sidedoor/internal/button"
	"github.com/navingamage/sidedoor/internal/chrome"
	"github.com/navingamage/sidedoor/internal/demo"
	"github.com/navingamage/sidedoor/internal/report"
)

// Version is set at build time.
var Version = "dev"

const usage = `sidedoor checks whether a website's quick exit button really hides the visit.

  sidedoor check <url>    visit a site, press its exit button, report what is left
  sidedoor demo           check four built-in sites, from leaky to safe
  sidedoor button <url>   print an exit button that passes, leading to <url>
  sidedoor version

Flags for check:
  --selector <css>   the exit button, when it cannot be guessed
  --pages <n>        pages to read before leaving (default 3)
  --settle <time>    pause after each page for late scripts (default 400ms)
  --timeout <time>   longest wait for any one page (default 20s)
  --strict           exit 1 for warnings as well as failures
  --json             print the report as JSON
  --show             open a real browser window and watch

Exit status: 0 the exit works, 1 it does not, 2 the check could not run.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(errw, "sidedoor:", err)
		return 2
	}
	if len(args) == 0 {
		fmt.Fprint(errw, usage)
		return 2
	}
	switch args[0] {
	case "check":
		return check(args[1:], out, errw)
	case "demo":
		return runDemo(out, errw)
	case "button":
		if len(args) != 2 || !strings.HasPrefix(args[1], "https://") || strings.ContainsAny(args[1], "\"<> ") {
			return fail(errors.New("give the https:// address the button should lead to, for example: sidedoor button https://www.bbc.co.uk/weather"))
		}
		fmt.Fprintf(out, "<!-- in the shared layout, first thing in <body> -->\n<style>\n%s\n</style>\n%s\n<script>\n%s</script>\n",
			button.CSS, fmt.Sprintf(button.Markup, args[1]), button.Script)
		return 0
	case "version", "--version":
		fmt.Fprintln(out, Version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	}
	return fail(fmt.Errorf("unknown command %q, try: sidedoor help", args[0]))
}

func check(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(errw)
	fs.Usage = func() { fmt.Fprint(errw, usage) }
	selector := fs.String("selector", "", "")
	pages := fs.Int("pages", 3, "")
	settle := fs.Duration("settle", 400*time.Millisecond, "")
	timeout := fs.Duration("timeout", 20*time.Second, "")
	strict := fs.Bool("strict", false, "")
	asJSON := fs.Bool("json", false, "")
	show := fs.Bool("show", false, "")

	// The flag package stops at the first plain argument. People put the
	// address first, so carry on after it.
	var urls []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		urls = append(urls, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(urls) != 1 {
		fmt.Fprintln(errw, "sidedoor: give one address to check")
		return 2
	}
	url := urls[0]
	if !strings.Contains(url, "://") {
		url = "https://" + url
	}
	o := audit.Options{
		URL: url, Selector: *selector, Pages: *pages, Settle: *settle,
		Browser: chrome.Options{Show: *show, Timeout: *timeout},
	}
	if isTerminal(errw) {
		o.Progress = func(s string) { fmt.Fprintf(errw, "\r\x1b[K  %s...", s) }
	}
	r, err := audit.Run(o)
	if o.Progress != nil {
		fmt.Fprint(errw, "\r\x1b[K")
	}
	if err != nil {
		fmt.Fprintln(errw, "sidedoor:", err)
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		enc.Encode(r)
	} else {
		report.Text(out, r, isTerminal(out))
	}
	if r.Count(audit.Fail) > 0 || *strict && r.Count(audit.Warn) > 0 {
		return 1
	}
	return 0
}

func runDemo(out, errw io.Writer) int {
	s, err := demo.Start()
	if err != nil {
		fmt.Fprintln(errw, "sidedoor:", err)
		return 2
	}
	defer s.Close()
	reports := make([]*audit.Report, len(s.Sites))
	errs := make([]error, len(s.Sites))
	var wg sync.WaitGroup
	for i, site := range s.Sites {
		wg.Go(func() {
			reports[i], errs[i] = audit.Run(audit.Options{URL: site.URL, Pages: 3})
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		fmt.Fprintln(errw, "sidedoor:", err)
		return 2
	}
	for i, r := range reports {
		r.URL = s.Sites[i].Name + ": " + s.Sites[i].About
		report.Text(out, r, isTerminal(out))
	}
	return 0
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
