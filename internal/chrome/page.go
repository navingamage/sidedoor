package chrome

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// M is shorthand for a JSON object.
type M = map[string]any

// Context is an isolated set of cookies, storage and history, the same thing
// an incognito window is.
type Context struct {
	b  *Browser
	id string
}

// Target is a tab or worker as Chrome lists it.
type Target struct {
	ID      string `json:"targetId"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Context string `json:"browserContextId"`
}

// NewContext opens an isolated context.
func (b *Browser) NewContext() (*Context, error) {
	var out struct {
		ID string `json:"browserContextId"`
	}
	if err := b.Call("Target.createBrowserContext", nil, &out); err != nil {
		return nil, err
	}
	return &Context{b: b, id: out.ID}, nil
}

// DefaultContext is the ordinary profile, the only one that writes history to
// disk.
func (b *Browser) DefaultContext() *Context { return &Context{b: b} }

// Close discards the context and everything in it.
func (c *Context) Close() {
	if c.id != "" {
		c.b.Call("Target.disposeBrowserContext", M{"browserContextId": c.id}, nil)
	}
}

// Targets lists the open tabs in this context.
func (c *Context) Targets() ([]Target, error) {
	var out struct {
		Infos []Target `json:"targetInfos"`
	}
	if err := c.b.Call("Target.getTargets", nil, &out); err != nil {
		return nil, err
	}
	var tabs []Target
	for _, t := range out.Infos {
		if t.Type == "page" && (c.id == "" || t.Context == c.id) {
			tabs = append(tabs, t)
		}
	}
	return tabs, nil
}

// Page is one attached tab.
type Page struct {
	ctx     *Context
	target  string
	session string
	remove  []func()
}

// NewPage opens a tab.
func (c *Context) NewPage() (*Page, error) {
	params := M{"url": "about:blank"}
	if c.id != "" {
		params["browserContextId"] = c.id
	}
	var out struct {
		ID string `json:"targetId"`
	}
	if err := c.b.Call("Target.createTarget", params, &out); err != nil {
		return nil, err
	}
	return c.Attach(out.ID)
}

// Attach connects to a tab that is already open.
func (c *Context) Attach(target string) (*Page, error) {
	var out struct {
		ID string `json:"sessionId"`
	}
	if err := c.b.Call("Target.attachToTarget", M{"targetId": target, "flatten": true}, &out); err != nil {
		return nil, err
	}
	p := &Page{ctx: c, target: target, session: out.ID}
	for _, d := range []string{"Page.enable", "Runtime.enable", "Network.enable"} {
		if err := p.Call(d, nil, nil); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Target is the tab's identifier.
func (p *Page) Target() string { return p.target }

// Close shuts the tab.
func (p *Page) Close() {
	for _, r := range p.remove {
		r()
	}
	p.ctx.b.Call("Target.closeTarget", M{"targetId": p.target}, nil)
}

// Call sends a command to this tab.
func (p *Page) Call(method string, params, out any) error {
	return p.ctx.b.conn.call(p.session, method, params, out)
}

// On runs h for every event of the given method on this tab.
func (p *Page) On(method string, h func(json.RawMessage)) {
	p.remove = append(p.remove, p.ctx.b.conn.on(func(e Event) {
		if e.Session == p.session && e.Method == method {
			h(e.Params)
		}
	}))
}

// Goto navigates and waits for the load event.
func (p *Page) Goto(url string) error {
	loaded := make(chan struct{}, 1)
	remove := p.ctx.b.conn.on(func(e Event) {
		if e.Session == p.session && e.Method == "Page.loadEventFired" {
			select {
			case loaded <- struct{}{}:
			default:
			}
		}
	})
	defer remove()
	var out struct {
		Error string `json:"errorText"`
	}
	if err := p.Call("Page.navigate", M{"url": url}, &out); err != nil {
		return err
	}
	if out.Error != "" {
		return fmt.Errorf("opening %s: %s", url, out.Error)
	}
	select {
	case <-loaded:
		return nil
	case <-p.ctx.b.conn.done:
		return ErrClosed
	case <-time.After(p.ctx.b.conn.timeout):
		return fmt.Errorf("opening %s: the page did not finish loading in %s", url, p.ctx.b.conn.timeout)
	}
}

// Eval runs a JavaScript expression, waits for it if it is a promise, and
// decodes the value into out.
func (p *Page) Eval(expr string, out any) error {
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	err := p.Call("Runtime.evaluate", M{
		"expression": expr, "returnByValue": true, "awaitPromise": true, "userGesture": true,
	}, &res)
	if err != nil {
		return err
	}
	if res.Exception != nil {
		msg := res.Exception.Exception.Description
		if msg == "" {
			msg = res.Exception.Text
		}
		return errors.New(strings.SplitN(msg, "\n", 2)[0])
	}
	if out == nil || len(res.Result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(res.Result.Value, out)
}

// Click presses and releases the left mouse button at a point in the viewport.
func (p *Page) Click(x, y float64) error {
	for _, t := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := M{"type": t, "x": x, "y": y}
		if t != "mouseMoved" {
			params["button"] = "left"
			params["clickCount"] = 1
		}
		if err := p.Call("Input.dispatchMouseEvent", params, nil); err != nil {
			return err
		}
	}
	return nil
}

// Press taps a named key such as Shift or Escape.
func (p *Page) Press(key string, code int) error {
	mods := 0
	name := key
	if key == "Shift" {
		mods = 8
		name = "ShiftLeft"
	}
	if err := p.Call("Input.dispatchKeyEvent", M{"type": "rawKeyDown", "key": key, "code": name, "windowsVirtualKeyCode": code, "modifiers": mods}, nil); err != nil {
		return err
	}
	return p.Call("Input.dispatchKeyEvent", M{"type": "keyUp", "key": key, "code": name, "windowsVirtualKeyCode": code}, nil)
}

// Type inserts text into the focused element the way a keyboard or an input
// method would, so length limits and scripts that watch typing both apply.
func (p *Page) Type(text string) error {
	return p.Call("Input.insertText", M{"text": text}, nil)
}

// SetCookies puts name=value pairs in place before a page is opened, to arrive
// signed in.
func (p *Page) SetCookies(url string, pairs []string) error {
	var cookies []M
	for _, c := range pairs {
		name, value, ok := strings.Cut(c, "=")
		if !ok || name == "" {
			return fmt.Errorf("write the cookie as name=value, not %q", c)
		}
		cookies = append(cookies, M{"name": name, "value": value, "url": url})
	}
	if len(cookies) == 0 {
		return nil
	}
	return p.Call("Network.setCookies", M{"cookies": cookies}, nil)
}

// OnDialog answers every alert, question and "Leave site?" box with yes, since
// an open one stops the page. seen is told what kind each was and what it said.
func (p *Page) OnDialog(seen func(kind, text string)) {
	p.On("Page.javascriptDialogOpening", func(raw json.RawMessage) {
		var e struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}
		json.Unmarshal(raw, &e)
		if seen != nil {
			seen(e.Type, e.Message)
		}
		p.Call("Page.handleJavaScriptDialog", M{"accept": true}, nil)
	})
}

// Picture returns the viewport as a small JPEG, for a report.
func (p *Page) Picture() ([]byte, error) {
	var out struct {
		Data string `json:"data"`
	}
	if err := p.Call("Page.captureScreenshot", M{"format": "jpeg", "quality": 60}, &out); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(out.Data)
}

// Screenshot returns the viewport as a PNG.
func (p *Page) Screenshot() ([]byte, error) {
	var out struct {
		Data string `json:"data"`
	}
	if err := p.Call("Page.captureScreenshot", M{"format": "png"}, &out); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(out.Data)
}

// Entry is one page in a tab's Back and Forward list.
type Entry struct {
	ID    int    `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

// History returns the Back and Forward list and the current position in it.
func (p *Page) History() (entries []Entry, current int, err error) {
	var out struct {
		Current int     `json:"currentIndex"`
		Entries []Entry `json:"entries"`
	}
	err = p.Call("Page.getNavigationHistory", nil, &out)
	return out.Entries, out.Current, err
}

// WaitFor polls until ok returns true or the time runs out.
func WaitFor(limit time.Duration, ok func() bool) bool {
	deadline := time.Now().Add(limit)
	for {
		if ok() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(40 * time.Millisecond)
	}
}
