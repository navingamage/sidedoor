package audit

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/navingamage/sidedoor/internal/chrome"
)

// PageResult says whether one page has the button.
type PageResult struct {
	URL    string `json:"url"`
	Title  string `json:"title,omitempty"`
	Button string `json:"button,omitempty"` // its words, or empty when there is none
	InView bool   `json:"in_view"`
	Error  string `json:"error,omitempty"`
}

// Coverage is what a walk over the whole site found.
type Coverage struct {
	URL    string       `json:"url"`
	Pages  []PageResult `json:"pages"`
	Unseen int          `json:"unseen"` // known about, and past the limit
}

// Missing lists the pages with no button.
func (c *Coverage) Missing() []PageResult {
	var out []PageResult
	for _, p := range c.Pages {
		if p.Button == "" && p.Error == "" {
			out = append(out, p)
		}
	}
	return out
}

// Scan visits every page it can find on a site and looks for the button on each.
// One page without it is enough: that is the one somebody will be reading.
func Scan(o Options, limit int, skip *regexp.Regexp) (*Coverage, error) {
	if o.Settle == 0 {
		o.Settle = 400 * time.Millisecond
	}
	b, err := chrome.Launch(o.Browser)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	ctx, err := b.NewContext()
	if err != nil {
		return nil, err
	}
	a := &auditor{o: o, b: b}

	c := &Coverage{URL: o.URL}
	first, links, at, err := a.look(ctx, o.URL)
	if err != nil {
		return nil, err
	}
	a.host = hostOf(at)
	c.Pages = append(c.Pages, first)
	known := map[string]bool{plain(o.URL): true, plain(at): true}
	var queue []string
	add := func(list []string) {
		for _, l := range list {
			if k := plain(l); !known[k] && sameSite(hostOf(l), a.host) && (skip == nil || !skip.MatchString(l)) {
				known[k] = true
				queue = append(queue, l)
			}
		}
	}
	add(links)
	add(sitemap(originOf(at)+"/sitemap.xml", 0))

	for len(queue) > 0 && len(c.Pages) < limit {
		n := min(len(queue), 6, limit-len(c.Pages))
		batch := queue[:n]
		queue = slices.Clone(queue[n:])
		results := make([]PageResult, n)
		found := make([][]string, n)
		var wg sync.WaitGroup
		for i, u := range batch {
			wg.Go(func() {
				var err error
				if results[i], found[i], _, err = a.look(ctx, u); err != nil {
					results[i] = PageResult{URL: u, Error: err.Error()}
				}
			})
		}
		wg.Wait()
		c.Pages = append(c.Pages, results...)
		for _, l := range found {
			add(l)
		}
		if o.Progress != nil {
			o.Progress(fmt.Sprintf("%d looked at, %d more to go", len(c.Pages), len(queue)))
		}
	}
	c.Unseen = len(queue)
	return c, nil
}

// look opens one page in a tab of its own.
func (a *auditor) look(ctx *chrome.Context, address string) (PageResult, []string, string, error) {
	r := PageResult{URL: address}
	p, err := a.page(ctx, nil)
	if err != nil {
		return r, nil, "", err
	}
	defer p.Close()
	if err := a.open(p, address); err != nil {
		return r, nil, "", err
	}
	s, err := a.find(p)
	if err != nil {
		return r, nil, "", err
	}
	if s != nil {
		r.Button, r.InView = s.Text, s.InView
		if r.Button == "" {
			r.Button = "(no words)"
		}
	}
	var here struct {
		URL, Title string
		Links      []string
	}
	if err := p.Eval("({URL: location.href, Title: document.title, Links: ("+linksJS+")()})", &here); err != nil {
		return r, nil, "", err
	}
	if a.host != "" && !sameSite(hostOf(here.URL), a.host) {
		return r, nil, here.URL, errors.New("it leads to another site")
	}
	r.Title = here.Title
	return r, here.Links, here.URL, nil
}

// plain is an address without the parts that do not change the page.
func plain(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return s
	}
	u.Fragment = ""
	return strings.TrimSuffix(u.String(), "/")
}

var files = regexp.MustCompile(`(?i)\.(pdf|docx?|zip|jpe?g|png|gif|mp4|xml)$`)

// sitemap reads the list a site gives to search engines, if it has one.
func sitemap(address string, depth int) []string {
	client := http.Client{Timeout: 10 * time.Second}
	res, err := client.Get(address)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var doc struct {
		Pages []string `xml:"url>loc"`
		Maps  []string `xml:"sitemap>loc"`
	}
	if res.StatusCode != http.StatusOK || xml.NewDecoder(io.LimitReader(res.Body, 20<<20)).Decode(&doc) != nil {
		return nil
	}
	var out []string
	for _, p := range doc.Pages {
		if p = strings.TrimSpace(p); !files.MatchString(p) {
			out = append(out, p)
		}
	}
	if depth == 0 {
		for _, m := range doc.Maps {
			if m = strings.TrimSpace(m); sameSite(hostOf(m), hostOf(address)) {
				out = append(out, sitemap(m, 1)...)
			}
		}
	}
	return out
}
