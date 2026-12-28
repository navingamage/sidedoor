package audit

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/navingamage/sidedoor/internal/chrome"
)

// probes repeats the exit under conditions the main visit does not cover. Each
// has a context of its own, so they can run side by side without sharing
// anything.
func (a *auditor) probes() error {
	list := []struct {
		name string
		run  func(*chrome.Context) ([]Finding, error)
	}{
		{"on a phone", a.phone},
		{"on a slow connection", a.slow},
		{"without JavaScript", a.noScript},
		{"from the keyboard", a.keyboard},
		{"with something typed", a.typed},
	}
	found := make([][]Finding, len(list))
	errs := make([]error, len(list))
	var wg sync.WaitGroup
	a.o.Progress("trying it on a phone, on a slow connection, without JavaScript, from the keyboard and with something typed")
	for i, probe := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, err := a.b.NewContext()
			if err != nil {
				errs[i] = err
				return
			}
			defer ctx.Close()
			found[i], errs[i] = probe.run(ctx)
		}()
	}
	wg.Wait()
	for i := range list {
		if errs[i] != nil {
			return fmt.Errorf("trying the button %s: %w", list[i].name, errs[i])
		}
		a.r.Findings = append(a.r.Findings, found[i]...)
	}
	return nil
}

// start is the page the probes use: the first one that had a button.
func (a *auditor) start() string { return a.r.Pages[0] }

func (a *auditor) left(ctx *chrome.Context, p *chrome.Page, limit time.Duration) bool {
	return chrome.WaitFor(limit, func() bool {
		tabs, err := ctx.Targets()
		if err != nil {
			return false
		}
		for _, t := range tabs {
			if t.ID == p.Target() {
				return !sameSite(hostOf(t.URL), a.host)
			}
		}
		return true
	})
}

func (a *auditor) phone(ctx *chrome.Context) ([]Finding, error) {
	p, err := a.page(ctx, nil)
	if err != nil {
		return nil, err
	}
	err = p.Call("Emulation.setDeviceMetricsOverride", chrome.M{"width": 375, "height": 667, "deviceScaleFactor": 2, "mobile": true}, nil)
	if err != nil {
		return nil, err
	}
	if err := a.open(p, a.start()); err != nil {
		return nil, err
	}
	s, err := a.find(p)
	if err != nil {
		return nil, err
	}
	a.photograph(p, shotPhone)
	switch {
	case s == nil:
		return []Finding{{Check: "reach", Level: Fail, Summary: "The button disappears on a phone-sized screen.",
			Fix: "Show it at every width. Phones are the device most often checked by someone else."}}, nil
	case !s.InView:
		return []Finding{{Check: "reach", Level: Fail, Summary: "On a phone the button is off screen when the page opens.",
			Fix: "Pin it with position: fixed."}}, nil
	case s.Covered != "":
		return []Finding{{Check: "reach", Level: Fail, Summary: "On a phone something covers the button when the page opens.",
			Evidence: []string{"covered by " + s.Covered}, Fix: "Give the button the highest z-index, above cookie notices and chat windows."}}, nil
	}
	if err := p.Eval("window.scrollTo({top: document.documentElement.scrollHeight, behavior: 'instant'})", nil); err != nil {
		return nil, err
	}
	time.Sleep(200 * time.Millisecond)
	if s, err = a.find(p); err != nil {
		return nil, err
	}
	if s == nil || !s.InView {
		return []Finding{{Check: "reach", Level: Fail, Summary: "On a phone the button scrolls out of reach.",
			Fix: "Pin it with position: fixed, so it is there wherever the reader has got to."}}, nil
	}
	found := []Finding{{Check: "reach", Level: Pass, Summary: "On a phone the button is always on screen."}}
	if s.W < target || s.H < target {
		found = append(found, Finding{Check: "size", Level: Warn, Summary: fmt.Sprintf("On a phone the button is %.0f by %.0f, which is easy to miss with a shaking thumb.", s.W, s.H),
			Fix: "Make it at least 44 by 44, with padding."})
	} else {
		found = append(found, Finding{Check: "size", Level: Pass, Summary: "On a phone the button is large enough to hit in a hurry."})
	}
	return found, nil
}

// target is the smallest comfortable touch target, in CSS pixels, from WCAG 2.5.5.
const target = 44

// slow holds back the destination's reply and photographs the screen. On a poor
// connection the browser keeps showing the old page until the new one answers,
// so a button that only navigates leaves the page up for as long as that takes.
func (a *auditor) slow(ctx *chrome.Context) ([]Finding, error) {
	p, err := a.page(ctx, nil)
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	var held []string
	p.On("Fetch.requestPaused", func(raw json.RawMessage) {
		var e struct {
			ID      string `json:"requestId"`
			Request struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		json.Unmarshal(raw, &e)
		if sameSite(hostOf(e.Request.URL), a.host) {
			p.Call("Fetch.continueRequest", chrome.M{"requestId": e.ID}, nil)
			return
		}
		mu.Lock()
		held = append(held, e.ID)
		mu.Unlock()
	})
	if err := a.open(p, a.start()); err != nil {
		return nil, err
	}
	s, err := a.find(p)
	if err != nil || s == nil {
		return nil, err
	}
	var title string
	if err := p.Eval("document.title", &title); err != nil {
		return nil, err
	}
	shot, err := p.Screenshot()
	if err != nil {
		return nil, err
	}
	before, err := ink(shot)
	if err != nil {
		return nil, err
	}
	err = p.Call("Fetch.enable", chrome.M{"patterns": []chrome.M{{"urlPattern": "*", "resourceType": "Document"}}}, nil)
	if err != nil {
		return nil, err
	}
	if err := a.press(p, s); err != nil {
		return nil, err
	}
	waiting := chrome.WaitFor(4*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(held) > 0
	})
	if !waiting {
		// It opened a new tab, or never asked for anything. The main visit has
		// already said so.
		return nil, nil
	}
	time.Sleep(300 * time.Millisecond)
	shot, err = p.Screenshot()
	if err != nil {
		return nil, err
	}
	a.photograph(p, shotSlow)
	after, err := ink(shot)
	if err != nil {
		return nil, err
	}
	// Chrome queues script calls while a page load is pending, so the title has
	// to come from the tab list.
	now, err := a.title(ctx, p)
	if err != nil {
		return nil, err
	}
	mu.Lock()
	for _, id := range held {
		p.Call("Fetch.continueRequest", chrome.M{"requestId": id}, nil)
	}
	mu.Unlock()

	if after > before/5 {
		return []Finding{{Check: "slow", Level: Fail, Summary: "On a slow connection the page stays on screen until the next site answers.",
			Fix: "Blank the page and change the title first, then navigate."}}, nil
	}
	if now == title && strings.TrimSpace(title) != "" {
		return []Finding{{Check: "slow", Level: Warn, Summary: "On a slow connection the page is hidden but the tab keeps its title.",
			Evidence: []string{"tab still says: " + short(title)}, Fix: "Change document.title when the button is pressed."}}, nil
	}
	return []Finding{{Check: "slow", Level: Pass, Summary: "On a slow connection the page is hidden at once."}}, nil
}

func (a *auditor) title(ctx *chrome.Context, p *chrome.Page) (string, error) {
	tabs, err := ctx.Targets()
	if err != nil {
		return "", err
	}
	for _, t := range tabs {
		if t.ID == p.Target() {
			return t.Title, nil
		}
	}
	return "", nil
}

func (a *auditor) noScript(ctx *chrome.Context) ([]Finding, error) {
	p, err := a.page(ctx, nil)
	if err != nil {
		return nil, err
	}
	if err := p.Call("Emulation.setScriptExecutionDisabled", chrome.M{"value": true}, nil); err != nil {
		return nil, err
	}
	if err := a.open(p, a.start()); err != nil {
		return nil, err
	}
	s, err := a.find(p)
	if err != nil {
		return nil, err
	}
	const fix = "Make the button a real link, <a href=\"https://...\">, so it works before and without script."
	if s == nil {
		return []Finding{{Check: "script", Level: Warn, Summary: "Without JavaScript there is no button at all.", Fix: fix}}, nil
	}
	if err := a.press(p, s); err != nil {
		return nil, err
	}
	tabs := 1
	responded := chrome.WaitFor(4*time.Second, func() bool {
		if open, err := ctx.Targets(); err == nil {
			tabs = len(open)
		}
		return tabs > 1 || a.left(ctx, p, 0)
	})
	if responded {
		return []Finding{{Check: "script", Level: Pass, Summary: "Works before the page's scripts have loaded."}}, nil
	}
	return []Finding{{Check: "script", Level: Warn, Summary: "The button does nothing until the page's scripts have loaded.", Fix: fix}}, nil
}

// focus presses Tab until it lands on the button, the way someone who does not
// use a mouse would.
func (a *auditor) focus(ctx *chrome.Context) (Finding, error) {
	p, err := a.page(ctx, nil)
	if err != nil {
		return Finding{}, err
	}
	defer p.Close()
	if err := a.open(p, a.start()); err != nil {
		return Finding{}, err
	}
	if s, err := a.find(p); err != nil || s == nil {
		return Finding{}, err
	}
	const limit, soon = 60, 5
	for n := 1; n <= limit; n++ {
		if err := p.Press("Tab", 9); err != nil {
			return Finding{}, err
		}
		var there bool
		if err := p.Eval(`(() => { let el = document.activeElement; while (el && el.shadowRoot && el.shadowRoot.activeElement) el = el.shadowRoot.activeElement; return !!el && (el === window.__sidedoor || window.__sidedoor.contains(el)) })()`, &there); err != nil {
			return Finding{}, err
		}
		if !there {
			continue
		}
		if n <= soon {
			return Finding{Check: "focus", Level: Pass, Summary: fmt.Sprintf("Tab reaches the button on press %d.", n)}, nil
		}
		return Finding{Check: "focus", Level: Note, Summary: fmt.Sprintf("It takes %d presses of Tab to reach the button.", n),
			Fix: "Put it first in the page. CSS can still place it anywhere."}, nil
	}
	return Finding{Check: "focus", Level: Warn, Summary: "The button cannot be reached with the Tab key.",
		Fix: "Use a link or a button element, near the start of the page."}, nil
}

// typed leaves a page with something half written on it. Many forms ask "Leave
// site?" at that point, which keeps the page up until somebody answers.
func (a *auditor) typed(ctx *chrome.Context) ([]Finding, error) {
	asked := false
	p, err := a.page(ctx, func(kind, _ string) {
		a.mu.Lock()
		asked = asked || kind == "beforeunload"
		a.mu.Unlock()
	})
	if err != nil {
		return nil, err
	}
	for _, at := range a.r.Pages {
		if err := a.open(p, at); err != nil {
			return nil, err
		}
		var box bool
		err := p.Eval(`(() => { for (const el of document.querySelectorAll('textarea,input:not([type]),input[type=text],input[type=email],input[type=search]')) {
  const r = el.getBoundingClientRect();
  if (r.width > 20 && r.height > 8 && !el.disabled && !el.readOnly) { el.focus(); return true }
} return false })()`, &box)
		if err != nil {
			return nil, err
		}
		if !box {
			continue
		}
		if err := p.Type("a"); err != nil {
			return nil, err
		}
		s, err := a.find(p)
		if err != nil || s == nil {
			return nil, err
		}
		if err := a.press(p, s); err != nil {
			return nil, err
		}
		a.left(ctx, p, 3*time.Second)
		a.mu.Lock()
		defer a.mu.Unlock()
		if asked {
			return []Finding{{Check: "asks", Level: Fail, Summary: "With something typed on the page, the browser asks \"Leave site?\" and waits for an answer.",
				Evidence: []string{"on " + short(at)}, Fix: "Remove the beforeunload handler before leaving, or let the exit button skip it."}}, nil
		}
		return []Finding{{Check: "asks", Level: Pass, Summary: "Leaves without a question, even with something typed on the page."}}, nil
	}
	return nil, nil // no page has anywhere to type
}

func (a *auditor) keyboard(ctx *chrome.Context) ([]Finding, error) {
	focus, err := a.focus(ctx)
	if err != nil {
		return nil, err
	}
	found, err := a.shortcut(ctx)
	if focus.Check != "" {
		found = append(found, focus)
	}
	return found, err
}

func (a *auditor) shortcut(ctx *chrome.Context) ([]Finding, error) {
	for _, k := range []struct {
		name string
		code int
	}{{"Shift", 16}, {"Escape", 27}} {
		p, err := a.page(ctx, nil)
		if err != nil {
			return nil, err
		}
		if err := a.open(p, a.start()); err != nil {
			return nil, err
		}
		for range 3 {
			if err := p.Press(k.name, k.code); err != nil {
				return nil, err
			}
			time.Sleep(80 * time.Millisecond)
		}
		if a.left(ctx, p, 1500*time.Millisecond) {
			return []Finding{{Check: "keyboard", Level: Pass, Summary: "Pressing " + k.name + " three times also leaves the site."}}, nil
		}
		p.Close()
	}
	return []Finding{{Check: "keyboard", Level: Note, Summary: "There is no keyboard shortcut for leaving.",
		Fix: "Pressing Shift three times is the convention GOV.UK uses."}}, nil
}
