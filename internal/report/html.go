package report

import (
	_ "embed"
	"encoding/base64"
	"html/template"
	"io"

	"github.com/navingamage/sidedoor/internal/audit"
)

//go:embed report.html
var page string

var tmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"picture": func(b []byte) template.URL {
		return template.URL("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b))
	},
}).Parse(page))

// HTML writes one file with everything in it, pictures included, that can be
// sent to somebody who will never run the tool.
func HTML(w io.Writer, r *audit.Report) error {
	type row struct {
		audit.Finding
		Mark string
	}
	var rows []row
	for _, l := range order {
		for _, f := range r.Findings {
			if f.Level != l {
				continue
			}
			mark := marks[l].symbol
			if f.Allowed && l != audit.Pass {
				mark = "~"
			}
			if l == audit.Pass {
				f.Fix = ""
			}
			rows = append(rows, row{f, mark})
		}
	}
	return tmpl.Execute(w, map[string]any{"Report": r, "Rows": rows, "Summary": Summary(r)})
}
