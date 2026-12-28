// Command sidedoor checks whether a website's quick exit button really hides
// the visit.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/navingamage/sidedoor/internal/audit"
	"github.com/navingamage/sidedoor/internal/button"
	"github.com/navingamage/sidedoor/internal/demo"
	"github.com/navingamage/sidedoor/internal/report"
)

// Version is set at build time. A copy from `go install` knows its own.
var Version = "dev"

const usage = `sidedoor checks whether a website's quick exit button really hides the visit.

  sidedoor check <url>    visit a site, press its exit button, report what is left
  sidedoor scan <url>     look for the button on every page of a site
  sidedoor demo           check four built-in sites, from leaky to safe
  sidedoor button <url>   print an exit button that passes, leading to <url>
  sidedoor version

Flags for check and scan:
  --selector <css>   the exit button, when it cannot be guessed
  --cookie <n=v>     a cookie to arrive with, to get past a sign-in (repeatable)
  --settle <time>    pause after each page for late scripts (default 400ms)
  --timeout <time>   longest wait for any one page (default 40s)
  --json             print the report as JSON
  --show             open a real browser window and watch

Flags for check:
  --pages <n>        pages to read before leaving (default 3)
  --html <file>      also write a report with pictures, to show other people
  --allow <checks>   findings you accept, by name: --allow keyboard,history
  --strict           exit 1 for warnings as well as failures

Flags for scan:
  --limit <n>        most pages to visit (default 200)
  --skip <regexp>    addresses to leave out, such as /admin/

Flags for demo:
  --serve            only start the four sites, so you can visit them yourself

Flags for button:
  --text <words>     what the button says (default "Exit this site")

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
	case "scan":
		return scan(args[1:], out, errw)
	case "demo":
		fs := flag.NewFlagSet("demo", flag.ContinueOnError)
		serve := fs.Bool("serve", false, "")
		if _, code := parse(fs, args[1:], errw); code >= 0 {
			return code
		}
		if *serve {
			return serveDemo(out, errw)
		}
		return runDemo(out, errw)
	case "button":
		return printButton(args[1:], out, errw)
	case "version", "--version":
		fmt.Fprintln(out, version())
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	}
	return fail(fmt.Errorf("unknown command %q, try: sidedoor help", args[0]))
}

// list is a flag that can be given more than once.
type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// parse reads flags wherever they are. The flag package stops at the first
// plain argument, and people put the address first. The int is an exit status,
// or -1 to carry on.
func parse(fs *flag.FlagSet, args []string, errw io.Writer) ([]string, int) {
	fs.SetOutput(errw)
	fs.Usage = func() { fmt.Fprint(errw, usage) }
	var plain []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0
			}
			return nil, 2
		}
		if fs.NArg() == 0 {
			return plain, -1
		}
		plain = append(plain, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// shared adds the flags that check and scan have in common.
func shared(fs *flag.FlagSet, o *audit.Options) (asJSON *bool) {
	fs.StringVar(&o.Selector, "selector", "", "")
	fs.Var((*list)(&o.Cookies), "cookie", "")
	fs.DurationVar(&o.Settle, "settle", 400*time.Millisecond, "")
	fs.DurationVar(&o.Browser.Timeout, "timeout", 40*time.Second, "")
	fs.BoolVar(&o.Browser.Show, "show", false, "")
	return fs.Bool("json", false, "")
}

// address reads the one address a command needs. Something on this computer is
// rarely served over https.
func address(plain []string, errw io.Writer) (string, bool) {
	if len(plain) != 1 {
		fmt.Fprintln(errw, "sidedoor: give one address to check")
		return "", false
	}
	if strings.Contains(plain[0], "://") {
		return plain[0], true
	}
	u, err := url.Parse("http://" + plain[0])
	if err == nil {
		if h := u.Hostname(); h == "localhost" || strings.HasSuffix(h, ".localhost") || net.ParseIP(h).IsLoopback() {
			return u.String(), true
		}
	}
	return "https://" + plain[0], true
}

func check(args []string, out, errw io.Writer) int {
	var o audit.Options
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	asJSON := shared(fs, &o)
	fs.IntVar(&o.Pages, "pages", 3, "")
	html := fs.String("html", "", "")
	allow := fs.String("allow", "", "")
	strict := fs.Bool("strict", false, "")
	plain, code := parse(fs, args, errw)
	if code >= 0 {
		return code
	}
	var ok bool
	if o.URL, ok = address(plain, errw); !ok {
		return 2
	}
	if *allow != "" {
		o.Allow = strings.Split(strings.ReplaceAll(*allow, " ", ""), ",")
	}
	o.Pictures = *html != ""
	stop := progress(&o, errw)
	r, err := audit.Run(o)
	stop()
	if err == nil && *html != "" {
		err = writeFile(*html, func(w io.Writer) error { return report.HTML(w, r) })
	}
	if err != nil {
		fmt.Fprintln(errw, "sidedoor:", err)
		return 2
	}
	if *asJSON {
		writeJSON(out, r)
	} else {
		report.Text(out, r, isTerminal(out))
	}
	onGitHub(errw, func(w io.Writer) { report.Markdown(w, r) }, func() { report.Annotate(errw, r) })
	if r.Count(audit.Fail) > 0 || *strict && r.Count(audit.Warn) > 0 {
		return 1
	}
	return 0
}

func scan(args []string, out, errw io.Writer) int {
	var o audit.Options
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	asJSON := shared(fs, &o)
	limit := fs.Int("limit", 200, "")
	skip := fs.String("skip", "", "")
	plain, code := parse(fs, args, errw)
	if code >= 0 {
		return code
	}
	var ok bool
	if o.URL, ok = address(plain, errw); !ok {
		return 2
	}
	var leave *regexp.Regexp
	if *skip != "" {
		var err error
		if leave, err = regexp.Compile(*skip); err != nil {
			fmt.Fprintln(errw, "sidedoor:", err)
			return 2
		}
	}
	stop := progress(&o, errw)
	c, err := audit.Scan(o, *limit, leave)
	stop()
	if err != nil {
		fmt.Fprintln(errw, "sidedoor:", err)
		return 2
	}
	if *asJSON {
		writeJSON(out, c)
	} else {
		report.Coverage(out, c, isTerminal(out))
	}
	onGitHub(errw, func(w io.Writer) { report.CoverageMarkdown(w, c) }, func() {})
	if len(c.Missing()) > 0 {
		return 1
	}
	return 0
}

func printButton(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("button", flag.ContinueOnError)
	text := fs.String("text", "Exit this site", "")
	plain, code := parse(fs, args, errw)
	if code >= 0 {
		return code
	}
	if len(plain) != 1 || !strings.HasPrefix(plain[0], "https://") || strings.ContainsAny(plain[0], "\"<> ") {
		fmt.Fprintln(errw, "sidedoor: give the https:// address the button should lead to, for example: sidedoor button https://www.bbc.co.uk/weather")
		return 2
	}
	fmt.Fprintf(out, "<!-- in the shared layout, first thing in <body> -->\n<style>\n%s\n</style>\n%s\n<script>\n%s</script>\n",
		button.CSS, button.Markup(plain[0], *text), button.Script)
	return 0
}

// progress shows what is happening on one line that is wiped afterwards.
func progress(o *audit.Options, errw io.Writer) (stop func()) {
	if !isTerminal(errw) {
		return func() {}
	}
	o.Progress = func(s string) { fmt.Fprintf(errw, "\r\x1b[K  %s...", s) }
	return func() { fmt.Fprint(errw, "\r\x1b[K") }
}

func writeJSON(out io.Writer, v any) {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func writeFile(name string, f func(io.Writer) error) error {
	file, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := f(file); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// onGitHub adds to the summary page of a GitHub Actions run, and marks the run
// with what was found.
func onGitHub(errw io.Writer, summary func(io.Writer), annotate func()) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return
	}
	annotate()
	name := os.Getenv("GITHUB_STEP_SUMMARY")
	if name == "" {
		return
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(errw, "sidedoor: could not write the summary:", err)
		return
	}
	defer f.Close()
	summary(f)
}

func version() string {
	if Version == "dev" {
		if b, ok := debug.ReadBuildInfo(); ok && b.Main.Version != "" && b.Main.Version != "(devel)" {
			return b.Main.Version
		}
	}
	return Version
}

func serveDemo(out, errw io.Writer) int {
	s, err := demo.Start()
	if err != nil {
		fmt.Fprintln(errw, "sidedoor:", err)
		return 2
	}
	defer s.Close()
	for _, site := range s.Sites {
		fmt.Fprintf(out, "%-8s %s  %s\n", site.Name, site.URL, site.About)
	}
	fmt.Fprintln(out, "\nCtrl+C stops them.")
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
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
