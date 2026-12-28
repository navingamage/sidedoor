package report

import (
	"strings"
	"testing"

	"github.com/navingamage/sidedoor/internal/audit"
)

func TestText(t *testing.T) {
	r := &audit.Report{URL: "https://example.org", Findings: []audit.Finding{
		{Check: "a", Level: audit.Pass, Summary: "fine", Fix: "never shown"},
		{Check: "b", Level: audit.Fail, Summary: strings.Repeat("word ", 30), Fix: "mend it", Evidence: []string{"1", "2", "3", "4", "5", "6", "7", "8"}},
	}}
	var b strings.Builder
	Text(&b, r, false)
	out := b.String()
	if strings.Index(out, "word") > strings.Index(out, "fine") {
		t.Error("failures should come before passes")
	}
	if strings.Contains(out, "never shown") || !strings.Contains(out, "→ mend it") || !strings.Contains(out, "and 2 more") {
		t.Errorf("unexpected output:\n%s", out)
	}
	if strings.Contains(out, "\x1b") {
		t.Error("colour was not asked for")
	}
	for _, line := range strings.Split(out, "\n") {
		if len([]rune(line)) > 80 {
			t.Errorf("line too long: %q", line)
		}
	}
	if !strings.Contains(out, "1 failure, 0 warnings") {
		t.Errorf("summary missing:\n%s", out)
	}
}
