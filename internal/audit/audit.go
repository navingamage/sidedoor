package audit

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/navingamage/sidedoor/internal/chrome"
)

//go:embed find.js
var findJS string

//go:embed links.js
var linksJS string

//go:embed leftovers.js
var leftoversJS string

// Options says what to visit and how.
type Options struct {
	URL      string
	Selector string        // finds the exit button, guessed when empty
	Pages    int           // how many pages to read before leaving
	Settle   time.Duration // pause after a page loads, for late scripts
	Cookies  []string      // name=value, to arrive signed in
	Allow    []string      // checks whose findings are accepted
	Pictures bool          // photograph the screen as evidence
	Browser  chrome.Options
	Progress func(string)
}

type spot struct {
	Text    string  `json:"text"`
	Tag     string  `json:"tag"`
	Href    string  `json:"href"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	InView  bool    `json:"inView"`
	Covered string  `json:"covered"`
}

type auditor struct {
	o    Options
	b    *chrome.Browser
	host string
	r    *Report

	mu     sync.Mutex
	shots  map[string][]byte
	titles []string // of the pages visited, as history will list them
}

// Run visits the site and reports what the exit button leaves behind.
func Run(o Options) (*Report, error) {
	if o.Pages < 1 {
		o.Pages = 1
	}
	if o.Settle == 0 {
		o.Settle = 400 * time.Millisecond
	}
	if o.Progress == nil {
		o.Progress = func(string) {}
	}
	for _, id := range o.Allow {
		if !slices.Contains(Checks, id) {
			return nil, fmt.Errorf("there is no check called %q, choose from: %s", id, strings.Join(Checks, ", "))
		}
	}
	b, err := chrome.Launch(o.Browser)
	if err != nil {
		return nil, err
	}
	defer b.Close()

	a := &auditor{o: o, b: b, r: &Report{URL: o.URL}, shots: map[string][]byte{}}
	left, told, err := a.visit()
	if err != nil {
		return nil, err
	}
	if left {
		if err := a.probes(); err != nil {
			return nil, err
		}
	}
	o.Progress("reading the browser's own history")
	b.Stop()
	a.diskHistory(told)
	for i := range a.r.Findings {
		a.r.Findings[i].Allowed = slices.Contains(o.Allow, a.r.Findings[i].Check)
	}
	for _, caption := range captions {
		if jpeg := a.shots[caption]; jpeg != nil {
			a.r.Shots = append(a.r.Shots, Shot{caption, jpeg})
		}
	}
	return a.r, nil
}

// The moments worth a photograph, in the order they are shown.
const (
	shotBefore = "Before the button is pressed"
	shotSlow   = "After pressing it, while the next site is still loading"
	shotBack   = "After pressing Back"
	shotPhone  = "On a phone"
)

var captions = []string{shotBefore, shotSlow, shotBack, shotPhone}

// photograph keeps a picture for the report. A picture that cannot be taken is
// not worth stopping for.
func (a *auditor) photograph(p *chrome.Page, caption string) {
	if !a.o.Pictures {
		return
	}
	if jpeg, err := p.Picture(); err == nil {
		a.mu.Lock()
		a.shots[caption] = jpeg
		a.mu.Unlock()
	}
}

// page opens a tab that is ready to visit the site.
func (a *auditor) page(ctx *chrome.Context, dialog func(kind, text string)) (*chrome.Page, error) {
	p, err := ctx.NewPage()
	if err != nil {
		return nil, err
	}
	p.OnDialog(dialog)
	return p, p.SetCookies(a.o.URL, a.o.Cookies)
}

func (a *auditor) find(p *chrome.Page) (*spot, error) {
	sel, _ := json.Marshal(a.o.Selector)
	var s *spot
	err := p.Eval("("+findJS+")("+string(sel)+")", &s)
	return s, err
}

func (a *auditor) open(p *chrome.Page, address string) error {
	if err := p.Goto(address); err != nil {
		return err
	}
	time.Sleep(a.o.Settle)
	return nil
}

// press clicks the button with the mouse. When the button is off screen it is
// scrolled to first, because a determined visitor would do the same.
func (a *auditor) press(p *chrome.Page, s *spot) error {
	if !s.InView {
		if err := p.Eval("window.__sidedoor.scrollIntoView({block:'center',behavior:'instant'})", nil); err != nil {
			return err
		}
		again, err := a.find(p)
		if err != nil {
			return err
		}
		if again != nil {
			s = again
		}
	}
	if s.Covered != "" {
		return p.Eval("window.__sidedoor.click()", nil)
	}
	return p.Click(s.X, s.Y)
}

func short(s string) string {
	if r := []rune(s); len(r) > 90 {
		return string(r[:87]) + "..."
	}
	return s
}

// advice matches a site telling its visitors about history or private windows.
var advice = regexp.MustCompile(`(?i)(incognito|inprivate|inkognito|private (window|browsing|browser|tab)|(clear|delet|eras|remov)\w* (your |the |this |my )?(\w+ )?(browser |browsing |internet |web )?history` +
	`|(navegaci[oó]n|ventana) (privada|de inc[oó]gnito)|modo (de )?inc[oó]gnito|(borr|elimin)\w* .{0,25}historial` + // Spanish
	`|navigation priv[eé]e|(effac|supprim)\w* .{0,25}historique` + // French
	`|(navega[cç][aã]o|janela) (an[oôó]nima|privada)|(limp|apag|elimin)\w* .{0,25}hist[oó]rico` + // Portuguese
	`|private[snm]? (modus|fenster|surfen)|(browser)?verlauf .{0,20}l[oö]schen` + // German
	`|navigazione (in incognito|anonima|privata)|(cancell|elimin)\w* .{0,25}cronologia` + // Italian
	`|priv[eé](venster| browsen|navigatie)|geschiedenis .{0,20}(wissen|verwijderen))`) // Dutch

// visit is the main pass: read a few pages, leave, and look at what is left.
// It uses the browser's ordinary profile, the only one that keeps history.
func (a *auditor) visit() (left, told bool, err error) {
	ctx := a.b.DefaultContext()
	p, err := a.page(ctx, nil)
	if err != nil {
		return false, false, err
	}

	var mu sync.Mutex
	third := map[string]bool{}
	leaving := false
	var leftAt time.Time
	destStatus, destError := 0, ""
	docs := map[string]string{} // request id to URL, for page loads only

	p.On("Network.requestWillBeSent", func(raw json.RawMessage) {
		var e struct {
			ID      string `json:"requestId"`
			Type    string `json:"type"`
			Request struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		json.Unmarshal(raw, &e)
		mu.Lock()
		defer mu.Unlock()
		if e.Type == "Document" {
			docs[e.ID] = e.Request.URL
		}
		h := hostOf(e.Request.URL)
		if !leaving && a.host != "" && h != "" && !sameSite(h, a.host) && strings.HasPrefix(e.Request.URL, "http") {
			third[h] = true
		}
	})
	p.On("Network.responseReceived", func(raw json.RawMessage) {
		var e struct {
			ID       string `json:"requestId"`
			Response struct {
				Status int `json:"status"`
			} `json:"response"`
		}
		json.Unmarshal(raw, &e)
		mu.Lock()
		defer mu.Unlock()
		if u, ok := docs[e.ID]; ok && leaving && !sameSite(hostOf(u), a.host) {
			destStatus = e.Response.Status
		}
	})
	p.On("Network.loadingFailed", func(raw json.RawMessage) {
		var e struct {
			ID    string `json:"requestId"`
			Error string `json:"errorText"`
		}
		json.Unmarshal(raw, &e)
		mu.Lock()
		defer mu.Unlock()
		if u, ok := docs[e.ID]; ok && leaving && !sameSite(hostOf(u), a.host) {
			destError = e.Error
		}
	})
	p.On("Page.frameNavigated", func(raw json.RawMessage) {
		var e struct {
			Frame struct {
				Parent string `json:"parentId"`
				URL    string `json:"url"`
			} `json:"frame"`
		}
		json.Unmarshal(raw, &e)
		mu.Lock()
		defer mu.Unlock()
		if e.Frame.Parent == "" && leaving && leftAt.IsZero() && !sameSite(hostOf(e.Frame.URL), a.host) {
			leftAt = time.Now()
		}
	})

	mu.Lock()
	a.host = hostOf(a.o.URL)
	mu.Unlock()
	a.o.Progress("opening " + a.o.URL)
	if err := a.open(p, a.o.URL); err != nil {
		return false, false, err
	}
	// A redirect to www or to another domain changes who "we" are.
	var here struct{ URL, Title, Text string }
	const where = "({URL: location.href, Title: document.title, Text: document.body ? document.body.innerText : ''})"
	if err := p.Eval(where, &here); err != nil {
		return false, false, err
	}
	mu.Lock()
	a.host = hostOf(here.URL)
	mu.Unlock()

	var missing []string
	var exit *spot
	origins := map[string]bool{}
	visited := map[string]bool{}
	for {
		a.r.Pages = append(a.r.Pages, here.URL)
		visited[here.URL] = true
		origins[originOf(here.URL)] = true
		told = told || advice.MatchString(here.Text)
		if t := short(strings.TrimSpace(here.Title)); t != "" && !slices.Contains(a.titles, t) {
			a.titles = append(a.titles, t)
		}
		if exit, err = a.find(p); err != nil {
			return false, told, err
		}
		if exit == nil {
			missing = append(missing, short(here.URL))
		} else if a.r.Control == nil {
			a.r.Control = &Control{Text: exit.Text, Tag: exit.Tag, Href: exit.Href}
		}
		if len(a.r.Pages) >= a.o.Pages {
			break
		}
		next, err := a.follow(p, visited)
		if err != nil || !next {
			break
		}
		if err := p.Eval(where, &here); err != nil {
			return false, told, err
		}
	}

	if a.r.Control == nil {
		a.r.add("button", Fail, "No quick exit button was found.",
			"Add one to every page. If there is one already, point at it with --selector.", missing...)
		return false, told, nil
	}
	if len(missing) > 0 {
		a.r.add("button", Fail, fmt.Sprintf("%d of the %d pages visited had no exit button.", len(missing), len(a.r.Pages)),
			"Put the button in the shared layout so no page can miss it.", missing...)
	} else {
		a.r.add("button", Pass, fmt.Sprintf("Found %q on %s.", exit.Text, pagesVisited(len(a.r.Pages))), "")
	}
	if exit == nil {
		// The last page has no button, so go back to one that does.
		if err := a.open(p, a.r.Pages[0]); err != nil {
			return false, told, err
		}
		if exit, err = a.find(p); err != nil {
			return false, told, err
		}
		if exit == nil {
			return false, told, errors.New("the exit button was there on the first visit and gone on the second")
		}
	}

	a.o.Progress(fmt.Sprintf("pressing %q", exit.Text))
	before, err := ctx.Targets()
	if err != nil {
		return false, told, err
	}
	mu.Lock()
	leaving = true
	start := time.Now()
	mu.Unlock()
	a.photograph(p, shotBefore)
	if err := a.press(p, exit); err != nil {
		return false, told, err
	}

	known := map[string]bool{}
	for _, t := range before {
		known[t.ID] = true
	}
	var tabs []chrome.Target
	var fresh *chrome.Target
	moved := func() bool {
		if tabs, err = ctx.Targets(); err != nil {
			return false
		}
		fresh = nil
		self := false
		for i, t := range tabs {
			if t.ID == p.Target() {
				self = sameSite(hostOf(t.URL), a.host)
			} else if !known[t.ID] {
				fresh = &tabs[i]
			}
		}
		return !self
	}
	// Once a new tab is open the old one has either gone too or it is not going.
	var opened time.Time
	chrome.WaitFor(8*time.Second, func() bool {
		if moved() {
			return true
		}
		if fresh != nil && opened.IsZero() {
			opened = time.Now()
		}
		return fresh != nil && time.Since(opened) > 1500*time.Millisecond
	})
	time.Sleep(a.o.Settle)
	gone := moved()
	if err != nil {
		return false, told, err
	}

	if !gone && fresh == nil {
		a.r.add("leaves", Fail, "Pressing the button did not leave the site within 8 seconds.",
			"Give the button a plain link to the destination, and let script improve on it.")
		return false, told, nil
	}

	current := p
	if fresh != nil {
		a.r.Destination = fresh.URL
		if !gone {
			a.r.add("leaves", Fail, "The button opens a new tab and leaves this site open in the old one.",
				"Replace the page in the same tab with location.replace().", "still open: "+short(here.Title))
		}
	}
	if gone {
		for _, t := range tabs {
			if t.ID == p.Target() && a.r.Destination == "" {
				a.r.Destination = t.URL
			}
		}
		mu.Lock()
		if !leftAt.IsZero() {
			a.r.LeaveMS = leftAt.Sub(start).Milliseconds()
		}
		status, failure := destStatus, destError
		mu.Unlock()
		switch {
		case failure != "":
			a.r.add("leaves", Fail, "The page the button goes to does not load.", "Pick a destination that is always up.",
				a.r.Destination, failure)
		case status >= 400:
			a.r.add("leaves", Fail, fmt.Sprintf("The page the button goes to answers with an error (%d).", status),
				"Pick an ordinary page that would not look odd on screen.", a.r.Destination)
		default:
			a.r.add("leaves", Pass, fmt.Sprintf("Leaves for %s in %d ms.", hostOf(a.r.Destination), a.r.LeaveMS), "")
		}
	}

	a.o.Progress("looking for what was left behind")
	if gone {
		a.referrer(p)
	}
	entries, at, err := current.History()
	if err != nil {
		return true, told, err
	}
	if err := a.leftovers(ctx, p, gone, sortedKeys(origins)); err != nil {
		return true, told, err
	}
	a.thirdParties(third)
	if gone {
		if err := a.back(p, entries, at); err != nil {
			return true, told, err
		}
	}
	return true, told, nil
}

// follow clicks through to another page on the same site. It clicks the link
// itself and does not type the address, so a site that manages its own history
// gets the chance to.
func (a *auditor) follow(p *chrome.Page, visited map[string]bool) (bool, error) {
	var links []string
	if err := p.Eval("("+linksJS+")()", &links); err != nil {
		return false, err
	}
	for _, l := range links {
		if visited[l] || visited[l+"/"] {
			continue
		}
		q, _ := json.Marshal(l)
		click := `(u => { for (const a of document.querySelectorAll('a[href]')) if (a.origin + a.pathname + a.search === u) { a.click(); return } })(` + string(q) + `)`
		if err := p.Eval(click, nil); err != nil {
			return false, err
		}
		arrived := chrome.WaitFor(8*time.Second, func() bool {
			var ok bool
			p.Eval("location.origin + location.pathname + location.search === "+string(q)+" && document.readyState === 'complete'", &ok)
			return ok
		})
		if !arrived {
			return false, nil
		}
		time.Sleep(a.o.Settle)
		return true, nil
	}
	return false, nil
}

func (a *auditor) back(p *chrome.Page, entries []chrome.Entry, at int) error {
	var seen []string
	nearest := -1
	for i := at - 1; i >= 0; i-- {
		if sameSite(hostOf(entries[i].URL), a.host) {
			if nearest < 0 {
				nearest = i
			}
			name := entries[i].Title
			if name == "" {
				name = entries[i].URL
			}
			seen = append(seen, fmt.Sprintf("Back x%d: %s", at-i, short(name)))
		}
	}
	if nearest < 0 {
		a.r.add("back", Pass, "The Back button does not return to the site.", "")
		return nil
	}
	// Go there, so the finding is something that happened and not a guess.
	if err := p.Call("Page.navigateToHistoryEntry", chrome.M{"entryId": entries[nearest].ID}, nil); err != nil {
		return err
	}
	var now string
	returned := chrome.WaitFor(6*time.Second, func() bool {
		return p.Eval("location.href", &now) == nil && sameSite(hostOf(now), a.host)
	})
	if !returned {
		a.r.add("back", Warn, "The site is listed in this tab's Back menu, though going back did not show it.",
			"Leave with location.replace() so the entry is overwritten.", seen...)
		return nil
	}
	chrome.WaitFor(3*time.Second, func() bool {
		var ready bool
		return p.Eval("document.readyState === 'complete'", &ready) == nil && ready
	})
	a.photograph(p, shotBack)
	fix := "Leave with location.replace(), which overwrites the current entry."
	summary := "Pressing Back brings the site straight back."
	if at-nearest > 1 {
		summary = fmt.Sprintf("Pressing Back %d times brings the site back.", at-nearest)
	}
	if len(a.r.Pages) > 1 {
		fix += " Earlier pages stay in the list unless links between your own pages replace too. `sidedoor button` prints a script that does both."
	}
	a.r.add("back", Fail, summary, fix, seen...)
	return nil
}

func (a *auditor) referrer(p *chrome.Page) {
	var ref string
	if p.Eval("document.referrer", &ref) != nil {
		return
	}
	if to, err := url.Parse(a.r.Destination); err == nil && strings.Contains(strings.ToLower(to.RawQuery), a.host) {
		a.r.add("referrer", Warn, "The address it goes to has this site's name in it, where anyone can read it.",
			"Link to a plain address, with no source or return address on the end.", short(a.r.Destination))
		return
	}
	if sameSite(hostOf(ref), a.host) {
		a.r.add("referrer", Warn, "The destination is told which site the visitor came from.",
			`Add rel="noreferrer" to the link, or a no-referrer policy to the page.`, ref)
		return
	}
	a.r.add("referrer", Pass, "The destination is not told where the visitor came from.", "")
}

func (a *auditor) thirdParties(hosts map[string]bool) {
	var ads, others []string
	for _, h := range sortedKeys(hosts) {
		if isTracker(h) {
			ads = append(ads, h)
		} else {
			others = append(others, h)
		}
	}
	switch {
	case len(ads) > 0:
		a.r.add("trackers", Warn, "Advertising or analytics companies were told about this visit.",
			"Remove them from these pages. An advert that follows the visitor home undoes the exit.", ads...)
	case len(others) > 0:
		a.r.add("trackers", Note, "Other companies' servers were contacted during the visit.",
			"Host fonts, scripts and images yourself where you can.", others...)
	default:
		a.r.add("trackers", Pass, "No other company was contacted during the visit.", "")
	}
}

type leftovers struct {
	Local     []string `json:"local"`
	Session   []string `json:"session"`
	Databases []string `json:"databases"`
	Caches    []string `json:"caches"`
	Workers   int      `json:"workers"`
}

// leftovers reads cookies and storage the way a developer tools panel would.
// Storage can only be read from a page on the same origin, so it serves a blank
// one from memory: the site itself is never contacted again and gets no chance
// to put anything back.
func (a *auditor) leftovers(ctx *chrome.Context, exited *chrome.Page, gone bool, origins []string) error {
	var cookies struct {
		Cookies []struct {
			Name     string `json:"name"`
			Domain   string `json:"domain"`
			Session  bool   `json:"session"`
			HTTPOnly bool   `json:"httpOnly"`
		} `json:"cookies"`
	}
	if err := a.b.Call("Storage.getCookies", nil, &cookies); err != nil {
		return err
	}
	var kept []string
	serverOnly := false
	for _, c := range cookies.Cookies {
		if !sameSite(strings.TrimPrefix(c.Domain, "."), a.host) {
			continue
		}
		life := "until the browser closes"
		if !c.Session {
			life = "stays after the browser closes"
		}
		serverOnly = serverOnly || c.HTTPOnly
		kept = append(kept, fmt.Sprintf("cookie %s (%s)", c.Name, life))
	}

	for _, o := range origins {
		blank, err := ctx.NewPage()
		if err != nil {
			return err
		}
		l, err := readBlank(blank, o)
		blank.Close()
		if err != nil {
			return err
		}
		for _, k := range l.Local {
			kept = append(kept, "local storage: "+short(k))
		}
		for _, k := range l.Databases {
			kept = append(kept, "database: "+short(k))
		}
		for _, k := range l.Caches {
			kept = append(kept, "offline cache: "+short(k))
		}
		if l.Workers > 0 {
			kept = append(kept, "a service worker")
		}
		if gone {
			// Session storage belongs to the tab, so it has to be read in the
			// tab that was left. That moves the tab, which is why the Back list
			// is copied before this runs.
			var dest string
			exited.Eval("location.href", &dest)
			if s, err := readBlank(exited, o); err == nil {
				for _, k := range s.Session {
					kept = append(kept, "session storage: "+short(k))
				}
			}
			exited.Call("Fetch.disable", nil, nil)
			if strings.HasPrefix(dest, "http") {
				exited.Goto(dest)
			}
		}
	}
	if len(kept) == 0 {
		a.r.add("storage", Pass, "No cookies or stored data were left behind.", "")
		return nil
	}
	fix := "Clear these when the button is pressed."
	if serverOnly {
		fix += " Script cannot reach HttpOnly cookies: answer the exit from your server with a Clear-Site-Data header."
	}
	a.r.add("storage", Warn, "The browser still holds data that names this site.", fix, kept...)
	return nil
}

func readBlank(p *chrome.Page, origin string) (leftovers, error) {
	var l leftovers
	p.On("Fetch.requestPaused", func(raw json.RawMessage) {
		var e struct {
			ID string `json:"requestId"`
		}
		json.Unmarshal(raw, &e)
		p.Call("Fetch.fulfillRequest", chrome.M{
			"requestId": e.ID, "responseCode": 200,
			"responseHeaders": []chrome.M{{"name": "Content-Type", "value": "text/html"}},
			"body":            base64.StdEncoding.EncodeToString([]byte("<!doctype html><title></title>")),
		}, nil)
	})
	if err := p.Call("Network.setBypassServiceWorker", chrome.M{"bypass": true}, nil); err != nil {
		return l, err
	}
	if err := p.Call("Fetch.enable", chrome.M{"patterns": []chrome.M{{"urlPattern": "*"}}}, nil); err != nil {
		return l, err
	}
	if err := p.Goto(origin + "/sidedoor-blank"); err != nil {
		return l, err
	}
	err := p.Eval("("+leftoversJS+")()", &l)
	return l, err
}

// diskHistory looks for the visit in the History file Chrome writes, after the
// browser has shut. Every site leaves this and none can remove it, so the only
// question is whether the visitor was told.
func (a *auditor) diskHistory(told bool) {
	raw, err := os.ReadFile(filepath.Join(a.b.Profile(), "Default", "History"))
	if err != nil || !strings.Contains(string(raw), a.host) {
		return
	}
	const fact = "The visit is in the browser's own history. No website can remove that."
	var listed []string
	for _, t := range a.titles {
		listed = append(listed, "listed as: "+t)
	}
	if told {
		a.r.add("history", Note, fact+" The site does tell visitors about it.",
			"Plain page titles help too, since these are what the list shows.", listed...)
		return
	}
	a.r.add("history", Warn, fact+" None of the pages visited say so.",
		"Next to the button, explain private windows and how to clear history. Plain page titles help too, since these are what the list shows.", listed...)
}

func pagesVisited(n int) string {
	if n == 1 {
		return "the one page visited"
	}
	return fmt.Sprintf("all %d pages visited", n)
}
