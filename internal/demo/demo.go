// Package demo serves four versions of the same made-up support site, each
// with a different quick exit button, and an ordinary page for them to leave to.
package demo

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"strings"

	"github.com/navingamage/sidedoor/internal/button"
)

// Site is one running demo.
type Site struct {
	Name  string
	About string
	URL   string
}

// Server is the whole set.
type Server struct {
	Sites []Site
	Decoy string
	close []func()
}

type variant struct {
	name, about string
	head, exit  string // %s is the address to leave to
	bodyEnd     string
	cookies     bool
	advice      bool
	message     bool // a box to write in, on a page that asks before it closes
}

// Many sites guard a half-written message this way.
const messageForm = `<form><label>Send us a message <textarea name="message"></textarea></label></form>
<script>document.querySelector('textarea').addEventListener('input', () => addEventListener('beforeunload', (e) => e.preventDefault()));</script>`

var variants = []variant{
	{
		name:  "leaky",
		about: "a script that sets location.href, the way most of these buttons are written",
		head:  `<style>.quick-exit{float:right;padding:14px}</style>`,
		exit:  `<button class="quick-exit" onclick="location.href='%s'">Quick exit</button>`,
		bodyEnd: `<script>localStorage.setItem('last-guide', document.title); sessionStorage.setItem('step', '2');</script>
<img src="%s/pixel.gif" alt="" width="1" height="1">`,
		cookies: true,
	},
	{
		name:  "newtab",
		about: "a link that opens a new tab and leaves this one where it was",
		head:  `<style>.quick-exit{position:fixed;top:10px;right:10px;padding:14px;background:#b00020;color:#fff}</style>`,
		exit:  `<a class="quick-exit" href="%s" target="_blank">Leave this site</a>`,
	},
	{
		name:    "covered",
		about:   "a button that hides the page but forgets the tab title and the pages before it",
		head:    `<style>.quick-exit{position:fixed;top:10px;right:10px;padding:14px;background:#b00020;color:#fff}</style>`,
		exit:    `<a class="quick-exit" href="%s" onclick="event.preventDefault(); document.body.innerHTML=''; location.replace(this.href)">Exit this page</a>`,
		message: true,
	},
	{
		name:    "safe",
		about:   "the button that `sidedoor button` prints",
		head:    "<style>" + button.CSS + "</style><script src=\"/exit.js\" defer></script>",
		exit:    button.Markup("%s", "Exit this site"),
		cookies: false,
		bodyEnd: `<script>localStorage.setItem('last-guide', document.title); document.cookie = 'seen=1; max-age=86400; path=/';</script>`,
		advice:  true,
		message: true,
	},
}

var pages = []struct{ path, title, body string }{
	{"/", "Help with an abusive partner", "You are not alone, and what is happening is not your fault. These guides cover your options."},
	{"/planning", "Making a plan to leave", "Pick a time when they will be out. Keep documents, medicine and a charger somewhere you can reach."},
	{"/housing", "Finding somewhere safe to stay", "A refuge can take you in at short notice, with children, and will not share where you are."},
}

// Start serves every demo on this machine only.
func Start() (*Server, error) {
	s := &Server{}
	decoy, err := s.serve("localhost", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/pixel.gif" {
			w.Header().Set("Content-Type", "image/gif")
			w.Write([]byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\x00\x00\x00!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>Weather</title><h1>Weather</h1><p>Cloudy, 11 degrees.</p>`)
	}))
	if err != nil {
		return nil, err
	}
	s.Decoy = decoy
	for _, v := range variants {
		u, err := s.serve("127.0.0.1", site(v, decoy))
		if err != nil {
			s.Close()
			return nil, err
		}
		s.Sites = append(s.Sites, Site{Name: v.name, About: v.about, URL: u + "/"})
	}
	return s, nil
}

func (s *Server) serve(host string, h http.Handler) (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	srv := &http.Server{Handler: h}
	go srv.Serve(l)
	s.close = append(s.close, func() { srv.Close() })
	return fmt.Sprintf("http://%s:%d", host, l.Addr().(*net.TCPAddr).Port), nil
}

// Close stops every demo.
func (s *Server) Close() {
	for _, c := range s.close {
		c()
	}
}

func site(v variant, decoy string) http.Handler {
	fill := func(t string) string {
		if strings.Contains(t, "%s") {
			return fmt.Sprintf(t, decoy)
		}
		return t
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exit.js" {
			w.Header().Set("Content-Type", "text/javascript")
			fmt.Fprint(w, button.Script)
			return
		}
		for _, p := range pages {
			if p.path != r.URL.Path {
				continue
			}
			if v.cookies {
				http.SetCookie(w, &http.Cookie{Name: "visitor", Value: "8841", Path: "/", MaxAge: 86400, HttpOnly: true})
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, "<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width\"><title>%s</title><style>body{font:16px/1.5 system-ui;max-width:44rem;margin:1rem auto;padding:0 1rem}</style>%s</head><body>\n%s\n<h1>%s</h1>\n<nav>",
				html.EscapeString(p.title), v.head, fill(v.exit), html.EscapeString(p.title))
			for _, l := range pages {
				fmt.Fprintf(w, "<p><a href=\"%s\">%s</a></p>", l.path, html.EscapeString(l.title))
			}
			fmt.Fprint(w, "</nav>")
			for range 14 {
				fmt.Fprintf(w, "<p>%s</p>\n", html.EscapeString(p.body))
			}
			if v.message {
				fmt.Fprint(w, messageForm)
			}
			if v.advice {
				fmt.Fprint(w, "<p>The exit button hides this page. It cannot clear your browser history. Use a private window, or delete the history yourself.</p>")
			}
			fmt.Fprintf(w, "%s</body></html>", fill(v.bodyEnd))
			return
		}
		http.NotFound(w, r)
	})
}
