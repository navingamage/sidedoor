package report

import (
	"fmt"
	"io"

	"github.com/navingamage/sidedoor/internal/audit"
)

// Coverage writes which pages of a site have no button.
func Coverage(w io.Writer, c *audit.Coverage, colour bool) {
	paint := func(code, s string) string {
		if !colour {
			return s
		}
		return code + s + "\x1b[0m"
	}
	fmt.Fprintf(w, "\n%s\n\n", paint("\x1b[1m", c.URL))
	for _, p := range c.Pages {
		switch {
		case p.Error != "":
			fmt.Fprintf(w, "  %s %s\n      %s\n", paint("\x1b[2m", "?"), p.URL, paint("\x1b[2m", p.Error))
		case p.Button == "":
			fmt.Fprintf(w, "  %s %s\n", paint("\x1b[31m", "✗"), p.URL)
			if p.Title != "" {
				fmt.Fprintf(w, "      %s\n", paint("\x1b[2m", p.Title))
			}
		}
	}
	if n := low(c); n > 0 {
		fmt.Fprintf(w, "  %s %s\n", paint("\x1b[33m", "!"), wrap("On "+plural(n, "page")+" the button is there but not on the first screen.", 4))
	}
	fmt.Fprintf(w, "\n  %s\n\n", wrap(coverage(c), 2))
}

// low counts pages where the button has to be scrolled to.
func low(c *audit.Coverage) int {
	n := 0
	for _, p := range c.Pages {
		if p.Button != "" && !p.InView {
			n++
		}
	}
	return n
}

func coverage(c *audit.Coverage) string {
	n := len(c.Missing())
	s := fmt.Sprintf("The button is on every page. %s looked at.", plural(len(c.Pages), "page"))
	if n > 0 {
		s = fmt.Sprintf("%d of %s without an exit button.", n, plural(len(c.Pages), "page"))
	}
	if c.Unseen > 0 {
		s += fmt.Sprintf(" At least %d more not looked at: raise --limit to reach them.", c.Unseen)
	}
	return s
}
