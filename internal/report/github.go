package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/navingamage/sidedoor/internal/audit"
)

var words = map[audit.Level]string{audit.Fail: "❌ fail", audit.Warn: "⚠️ warning", audit.Note: "note", audit.Pass: "✅ pass"}

// cell makes text safe inside a Markdown table.
func cell(s string) string {
	return strings.NewReplacer("|", "\\|", "<", "&lt;", "\n", " ").Replace(s)
}

// Markdown writes the findings for the summary page of a GitHub Actions run.
func Markdown(w io.Writer, r *audit.Report) {
	fmt.Fprintf(w, "### Quick exit: %s\n\n%s\n\n| | Check | Finding | Fix |\n|---|---|---|---|\n", cell(r.URL), Summary(r))
	for _, l := range order {
		for _, f := range r.Findings {
			if f.Level != l {
				continue
			}
			word, fix := words[l], f.Fix
			if l == audit.Pass {
				fix = ""
			} else if f.Allowed {
				word, fix = "allowed", ""
			}
			fmt.Fprintf(w, "| %s | %s | %s | %s |\n", word, f.Check, cell(f.Summary), cell(fix))
		}
	}
	fmt.Fprintln(w)
}

// CoverageMarkdown does the same for a scan.
func CoverageMarkdown(w io.Writer, c *audit.Coverage) {
	fmt.Fprintf(w, "### Quick exit on every page: %s\n\n%s\n\n", cell(c.URL), coverage(c))
	for _, p := range c.Missing() {
		fmt.Fprintf(w, "- %s %s\n", cell(p.URL), cell(p.Title))
	}
	fmt.Fprintln(w)
}

// Annotate marks the run with each problem, in the form GitHub reads.
func Annotate(w io.Writer, r *audit.Report) {
	esc := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	for _, f := range r.Findings {
		if f.Allowed || f.Level != audit.Fail && f.Level != audit.Warn {
			continue
		}
		kind := "error"
		if f.Level == audit.Warn {
			kind = "warning"
		}
		fmt.Fprintf(w, "::%s title=Quick exit (%s)::%s\n", kind, f.Check, esc.Replace(strings.TrimSpace(f.Summary+" "+f.Fix)))
	}
}
