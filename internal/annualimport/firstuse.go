package annualimport

import (
	"strings"
	"time"
)

// FirstUse is a report field, never part of an upload or a device receipt.
// Only an individually timed call can supply its time, model and token count.
type FirstUse struct {
	Date   string `json:"date"`
	Time   string `json:"time,omitempty"`
	Model  string `json:"model,omitempty"`
	Tokens int64  `json:"tokens,omitempty"`
}

// FirstUseTracker belongs to one selection, or one account rebuild. Input
// order is unrelated to call order, even within the same imported batch.
type FirstUseTracker struct {
	first    FirstUse
	earliest time.Time
	dayOnly  bool
}

// Add receives the validated Beijing-local timestamp and its calendar date.
func (t *FirstUseTracker) Add(e Event, at time.Time, date string) {
	if e.Total() <= 0 || (t.first.Date != "" && date > t.first.Date) {
		return
	}
	if date != t.first.Date {
		*t = FirstUseTracker{first: FirstUse{Date: date}}
	}
	// A daily bucket's synthetic midnight and a multi-call turn's timestamp
	// cannot be compared to individual calls on the same day.
	if dailyClient(e.Client) || e.Requests() != 1 {
		t.first = FirstUse{Date: date}
		t.dayOnly = true
	}
	if t.dayOnly || (!t.earliest.IsZero() && at.After(t.earliest)) {
		return
	}
	if at.Equal(t.earliest) {
		// Keep the instant internally. A genuinely earlier call may still
		// resolve this tie later in the scan.
		t.first = FirstUse{Date: date}
		return
	}
	t.earliest = at
	t.first = FirstUse{Date: date, Time: at.Format(time.TimeOnly), Tokens: e.Total()}
	if ModelFamily(e.Model) != "" {
		t.first.Model = strings.TrimPrefix(e.Model, "custom-")
	}
}

func (t FirstUseTracker) Result() *FirstUse {
	if t.first.Date == "" {
		return nil
	}
	return &t.first
}
