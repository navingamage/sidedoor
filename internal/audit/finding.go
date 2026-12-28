// Package audit visits a site the way a frightened person would, presses its
// quick exit button, and works out what someone who picks up the device next
// could still see.
package audit

// Level says how much a finding matters.
type Level string

const (
	Pass Level = "pass"
	Note Level = "note" // true, worth knowing, and not something a site can fix
	Warn Level = "warn" // someone who goes looking will find it
	Fail Level = "fail" // someone who glances at the screen or presses Back will see it
)

// Finding is the answer to one question about the exit.
type Finding struct {
	Check    string   `json:"check"`
	Level    Level    `json:"level"`
	Summary  string   `json:"summary"`
	Evidence []string `json:"evidence,omitempty"`
	Fix      string   `json:"fix,omitempty"`
	Allowed  bool     `json:"allowed,omitempty"` // accepted with --allow, so it does not count
}

// Shot is a photograph of the screen at one moment, as a JPEG.
type Shot struct {
	Caption string
	JPEG    []byte
}

// Control is the exit button that was found.
type Control struct {
	Text string `json:"text"`
	Tag  string `json:"tag"`
	Href string `json:"href,omitempty"`
}

// Report is everything learned about one site.
type Report struct {
	URL         string    `json:"url"`
	Pages       []string  `json:"pages"`
	Control     *Control  `json:"control,omitempty"`
	Destination string    `json:"destination,omitempty"`
	LeaveMS     int64     `json:"leave_ms,omitempty"`
	Findings    []Finding `json:"findings"`
	Shots       []Shot    `json:"-"`
}

// Checks names everything that is looked at, for --allow.
var Checks = []string{"button", "leaves", "back", "slow", "asks", "reach", "size", "storage", "referrer", "trackers", "script", "focus", "keyboard", "history"}

func (r *Report) add(check string, level Level, summary, fix string, evidence ...string) {
	r.Findings = append(r.Findings, Finding{Check: check, Level: level, Summary: summary, Fix: fix, Evidence: evidence})
}

// Count returns how many findings sit at a level, leaving out the allowed ones.
func (r *Report) Count(l Level) int {
	n := 0
	for _, f := range r.Findings {
		if f.Level == l && !f.Allowed {
			n++
		}
	}
	return n
}
