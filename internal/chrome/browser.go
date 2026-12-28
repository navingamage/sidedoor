package chrome

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// Options says how to start the browser.
type Options struct {
	Path    string        // the Chrome binary, found automatically when empty
	Show    bool          // open a real window instead of running headless
	Timeout time.Duration // how long to wait for any single reply
}

// Browser is a running Chrome with a throwaway profile.
type Browser struct {
	conn    *conn
	cmd     *exec.Cmd
	profile string
	exited  chan struct{}
}

// Find returns the path of an installed Chrome or Chromium.
func Find() (string, error) {
	if p := os.Getenv("CHROME_PATH"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("CHROME_PATH points at %s, which does not exist", p)
		}
		return p, nil
	}
	if runtime.GOOS == "darwin" {
		for _, app := range []string{
			"Google Chrome.app/Contents/MacOS/Google Chrome",
			"Chromium.app/Contents/MacOS/Chromium",
			"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"Brave Browser.app/Contents/MacOS/Brave Browser",
		} {
			for _, root := range []string{"/Applications", filepath.Join(os.Getenv("HOME"), "Applications")} {
				p := filepath.Join(root, app)
				if _, err := os.Stat(p); err == nil {
					return p, nil
				}
			}
		}
	}
	if runtime.GOOS == "windows" {
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			for _, app := range []string{`Google\Chrome`, `Chromium`, `Microsoft\Edge`, `BraveSoftware\Brave-Browser`} {
				for _, exe := range []string{"chrome.exe", "msedge.exe", "brave.exe"} {
					p := filepath.Join(root, app, "Application", exe)
					if _, err := os.Stat(p); root != "" && err == nil {
						return p, nil
					}
				}
			}
		}
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no Chrome or Chromium found: install one, or set CHROME_PATH")
}

// Launch starts Chrome with an empty profile that is deleted on Close.
func Launch(o Options) (*Browser, error) {
	if o.Path == "" {
		p, err := Find()
		if err != nil {
			return nil, err
		}
		o.Path = p
	}
	if o.Timeout == 0 {
		o.Timeout = 40 * time.Second
	}
	profile, err := os.MkdirTemp("", "chrome-profile-")
	if err != nil {
		return nil, err
	}

	args := []string{
		"--remote-debugging-pipe",
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-default-apps",
		"--disable-sync",
		"--disable-extensions",
		"--disable-features=Translate,MediaRouter,OptimizationHints",
		"--password-store=basic",
		"--use-mock-keychain",
		"--mute-audio",
		"--window-size=1280,900",
	}
	if !o.Show {
		args = append(args, "--headless=new", "--hide-scrollbars")
	}
	// Chrome's sandbox needs user namespaces, which containers and hosted CI
	// runners commonly forbid.
	if runtime.GOOS == "linux" && (os.Geteuid() == 0 || os.Getenv("CI") != "") {
		args = append(args, "--no-sandbox")
	}
	fail := func(err error) (*Browser, error) {
		os.RemoveAll(profile)
		return nil, err
	}
	childIn, in, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	out, childOut, err := os.Pipe()
	if err != nil {
		childIn.Close()
		in.Close()
		return fail(err)
	}
	cmd := exec.Command(o.Path, args...)
	if err = handOver(cmd, childIn, childOut); err == nil {
		cmd.Args = append(cmd.Args, "about:blank")
		err = cmd.Start()
	}
	childIn.Close()
	childOut.Close()
	if err != nil {
		in.Close()
		out.Close()
		return fail(fmt.Errorf("starting %s: %w", o.Path, err))
	}

	b := &Browser{conn: newConn(out, in, max(o.Timeout, time.Minute)), cmd: cmd, profile: profile, exited: make(chan struct{})}
	go func() {
		cmd.Wait()
		close(b.exited)
	}()
	if err := b.conn.call("", "Browser.getVersion", nil, nil); err != nil {
		b.Close()
		return nil, fmt.Errorf("Chrome started but did not answer: %w", err)
	}
	// A first start on a cold, busy machine is slower than anything after it.
	b.conn.timeout = o.Timeout
	return b, nil
}

// Profile is the directory holding this browser's throwaway profile.
func (b *Browser) Profile() string { return b.profile }

// Stop ends the browser but leaves its profile on disk to be read.
func (b *Browser) Stop() {
	b.conn.call("", "Browser.close", nil, nil)
	select {
	case <-b.exited:
	case <-time.After(5 * time.Second):
		b.cmd.Process.Kill()
		<-b.exited
	}
	b.conn.w.Close()
}

// Close ends the browser and deletes its profile.
func (b *Browser) Close() {
	select {
	case <-b.exited:
	default:
		b.Stop()
	}
	// Chrome's helper processes can hold files open for a moment after the
	// main process has gone.
	for range 50 {
		if os.RemoveAll(b.profile) == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Call sends a command that belongs to the browser and not to any one page.
func (b *Browser) Call(method string, params, out any) error {
	return b.conn.call("", method, params, out)
}
