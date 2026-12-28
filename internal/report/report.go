// Package report prints an audit for a person to read.
package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/navingamage/sidedoor/internal/audit"
)

var marks = map[audit.Level]struct{ symbol, colour string }{
	audit.Pass: {"✓", "\x1b[32m"},
	audit.Note: {"·", "\x1b[2m"},
	audit.Warn: {"!", "\x1b[33m"},
	audit.Fail: {"✗", "\x1b[31m"},
}

// The worst news goes first.
var order = []audit.Level{audit.Fail, audit.Warn, audit.Note, audit.Pass}

// Text writes the findings, most serious first.
func Text(w io.Writer, r *audit.Report, colour bool) {
	paint := func(code, s string) string {
		if !colour {
			return s
		}
		return code + s + "\x1b[0m"
	}
	fmt.Fprintf(w, "\n%s\n", paint("\x1b[1m", r.URL))
	for _, l := range order {
		for _, f := range r.Findings {
			if f.Level != l {
				continue
			}
			m := marks[l]
			if f.Allowed && l != audit.Pass {
				m.symbol, m.colour, f.Fix = "~", "\x1b[2m", ""
				f.Summary += " (allowed)"
			}
			fmt.Fprintf(w, "\n  %s %s\n", paint(m.colour, m.symbol), wrap(f.Summary, 4))
			for i, e := range f.Evidence {
				if i == 6 {
					fmt.Fprintf(w, "      %s\n", paint("\x1b[2m", fmt.Sprintf("and %d more", len(f.Evidence)-i)))
					break
				}
				fmt.Fprintf(w, "      %s\n", paint("\x1b[2m", e))
			}
			if f.Fix != "" && l != audit.Pass {
				fmt.Fprintf(w, "    → %s\n", wrap(f.Fix, 6))
			}
		}
	}
	fmt.Fprintf(w, "\n  %s\n\n", Summary(r))
}

// Summary is the one line verdict.
func Summary(r *audit.Report) string {
	fails, warns := r.Count(audit.Fail), r.Count(audit.Warn)
	switch {
	case fails > 0:
		return fmt.Sprintf("This exit does not hide the visit: %s, %s.", plural(fails, "failure"), plural(warns, "warning"))
	case warns > 0:
		return fmt.Sprintf("The exit hides the page, with %s for someone who goes looking.", plural(warns, "trace"))
	default:
		return "The exit does everything a website can do."
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func wrap(s string, indent int) string {
	const width = 78
	var b strings.Builder
	col := indent
	for i, word := range strings.Fields(s) {
		n := len([]rune(word))
		if i > 0 {
			if col+1+n > width {
				b.WriteString("\n" + strings.Repeat(" ", indent))
				col = indent
			} else {
				b.WriteByte(' ')
				col++
			}
		}
		b.WriteString(word)
		col += n
	}
	return b.String()
}
