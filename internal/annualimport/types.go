// Package annualimport defines the exchange format for the optional personal
// report. No field in this protocol accepts a transcript, path or credential.
package annualimport

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
)

// Digest is a stable matching key, not an authentication credential. Usage
// identifiers are account-scoped. Device receipts are scoped to this report.
func Digest(kind, client, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("annual-2026/v1\x00" + kind + "\x00" + client + "\x00" + raw))
	return hex.EncodeToString(sum[:])
}

// Do not send arbitrary deployment names, URLs, provider aliases or paths.
var publicModel = regexp.MustCompile(`^(gpt-[0-9](\.[0-9]{1,2})?o?|o[1-9]|codex|claude|gemini|deepseek|qwen[0-9]?|glm|kimi|minimax|mimo|ernie)(-(mini|nano|pro|flash|fast|high|low|medium|xhigh|neon|max|lite|chat|preview|turbo|latest|thinking|codex|opus|sonnet|haiku|spark|astra|reasoner|v[0-9]|m[0-9]|k[0-9]|[0-9](\.[0-9]{1,2})?|20[0-9]{2}|[01][0-9]|[23][0-9]|20[0-9]{6})){0,7}$`)
var annualModel = regexp.MustCompile(`^(gpt-(5\.6|6(\.[12])?)-(sol|luna|terra)|gpt-image-2|codex-auto-review|claude-fable-5(-[12])?|gemini-4-(hydrogen|argon)(-tiered)?-(high|xhigh)|gemini-4-(argon|hydrogen|carbon)|gemini-3\.8-flash-tiered|deepseek-v4(\.1)?-(flash|pro)(-1017|-0813)?|glm-(5\.3(-flash)?|4-(long|9b|airx?|flashx))|qwen3\.8-(max|flash)|mimo-v2\.6-pro|ernie-5\.1|hy4(-flash-free)?)$`)
var gatewayModel = regexp.MustCompile(`^(deepseek-v4\.1-flash-(sg|free)|deepseek-v41-flash|gemini-4-argon-trial)$`)
var userModel = regexp.MustCompile(`^custom-[a-z0-9][a-z0-9.-]{0,35}$`)

func ValidClient(name string) bool {
	switch name {
	case "codex", "claude", "gemini", "antigravity", "magpie", "cockpit", "cockpit_session",
		"ccswitch", "antigravity_tools", "opencode", "pi", "zcode", "dsh", "workbuddy", "codebuddy",
		"cline", "kimi", "grok":
		return true
	}
	return dailyClient(name)
}

// Only explicitly supported, Beijing-day aggregates can carry a count and
// use the larger token allowance. Legacy Magpie events remain per request.
func dailyClient(name string) bool {
	return name == "ccswitch_daily" || name == "magpie_daily"
}

// ValidAgent accepts only public application labels, never raw provider,
// account, key, endpoint or user-defined names from a gateway ledger.
func ValidAgent(name string) bool {
	switch name {
	case "", "codex", "claude", "claude-desktop", "antigravity", "gemini", "workbuddy", "codebuddy",
		"dsh", "zcode", "opencode", "pi", "astrbot", "agy", "cursor", "windsurf", "trae", "kiro",
		"copilot", "cline", "kilo", "hermes", "openclaw", "magpie", "qwen", "kimi", "aider", "roo",
		"asyncopenai", "sdk", "other", "grok", "typesafe", "command_code", "ollama", "deepseek",
		"zhipu", "minimax", "anthropic":
		return true
	default:
		return false
	}
}

func SafeModel(s string) string {
	if len(s) <= 72 && (publicModel.MatchString(s) || annualModel.MatchString(s) || gatewayModel.MatchString(s) || platformModel.MatchString(s)) {
		return s
	}
	return "unknown"
}

// ValidUploadModel is for submitted data and explicit manual entry only.
// Automatic scanners must use SafeModel to avoid exposing private labels.
func ValidUploadModel(s string) bool {
	return SafeModel(s) == s || userModel.MatchString(s)
}

type Event struct {
	ID         string `json:"id"`
	Session    string `json:"session,omitempty"`
	Request    string `json:"request,omitempty"`
	Client     string `json:"client"`
	Agent      string `json:"agent,omitempty"`
	Channel    string `json:"channel,omitempty"`
	Model      string `json:"model"`
	At         string `json:"at"`
	Input      int64  `json:"input"`
	Output     int64  `json:"output"`
	CacheRead  int64  `json:"cacheRead"`
	CacheWrite int64  `json:"cacheWrite"`
	Reasoning  int64  `json:"reasoning"`
	// Daily aggregates and Grok Build turns report their original request count.
	Count int64 `json:"count,omitempty"`
	// Optional Beijing-night statistics for CSV day buckets only. The date
	// timestamp itself does not establish when those requests took place.
	NightRequests int64  `json:"nightRequests,omitempty"`
	Late          string `json:"late,omitempty"`
}

// CallingAgent labels native logs even when the caller is not explicitly
// sent. Proxy data without a known originating application stays unassigned.
func (e Event) CallingAgent() string {
	if e.Agent != "" {
		return e.Agent
	}
	if e.Client != "magpie" && ValidClient(e.Client) && ValidAgent(e.Client) {
		return e.Client
	}
	return ""
}

func (e Event) Total() int64    { return e.Input + e.Output + e.CacheRead + e.CacheWrite }
func (e Event) Requests() int64 { return max(1, e.Count) }
func (e Event) TokenLimit() int64 {
	if dailyClient(e.Client) {
		return 5_000_000_000
	}
	return 100_000_000
}

type Pair struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Exchange struct {
	Code string `json:"code"`
}

type Ticket struct {
	Token     string    `json:"token"`
	Account   string    `json:"account"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Upload struct {
	Year   int     `json:"year"`
	Device string  `json:"device"`
	Events []Event `json:"events"`
}

type Bucket struct {
	Tokens   int64 `json:"tokens"`
	Requests int64 `json:"requests"`
}

type Batch struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	Tokens    int64     `json:"tokens"`
	Requests  int64     `json:"requests"`
}

// Status and ClientTotals keep the original wire fields for older clients.
// Added is the sum of received records after any local reconciliation.
// Existing batches stay separate. Matched and Pending are always zero.
type Status struct {
	Matched  Bucket                      `json:"matched"`
	Added    Bucket                      `json:"added"`
	Pending  Bucket                      `json:"pending"`
	Batches  []Batch                     `json:"batches"`
	Clients  map[string]ClientTotals     `json:"clients"`
	Agents   map[string]Bucket           `json:"agents,omitempty"`
	Channels map[string]Bucket           `json:"channels,omitempty"`
	Families map[string]int64            `json:"families,omitempty"`
	Models   map[string]map[string]int64 `json:"models,omitempty"`
	Report   *AnnualReport               `json:"report,omitempty"`
}

type ClientTotals struct {
	Matched Bucket `json:"matched"`
	Added   Bucket `json:"added"`
	Pending Bucket `json:"pending"`
}

// AnnualReport is present only on the signed-in website's status response.
// The client supplies usage, not prices. All imported cost fields are zero.
type AnnualReport struct {
	Scope       string         `json:"scope"`
	UpdatedAt   string         `json:"updatedAt"`
	Start       string         `json:"start"`
	End         string         `json:"end"`
	DetailStart string         `json:"detailStart"`
	Days        int            `json:"days"`
	Users       int            `json:"users"`
	Totals      ReportTotals   `json:"totals"`
	Families    []*ReportGroup `json:"families"`
	Daily       []*ReportDay   `json:"daily"`
	ActiveDates []string       `json:"activeDates"`
}

type ReportTotals struct {
	Bucket
	Cost          float64 `json:"cost"`
	Cache         int64   `json:"cache"`
	NightDays     int     `json:"nightDays"`
	NightRequests int64   `json:"nightRequests"`
}

type ReportDay struct {
	Bucket
	Date          string  `json:"date"`
	Cost          float64 `json:"cost"`
	NightRequests int64   `json:"nightRequests"`
	Late          string  `json:"late"`
}

// DayTokens and NightDates let the website union the two sets of active
// dates and recompute peaks after adding usage on coincident calendar days.
type ReportGroup struct {
	Bucket
	Name       string           `json:"name"`
	Cost       float64          `json:"cost"`
	Days       int              `json:"days"`
	NightDays  int              `json:"nightDays"`
	Late       string           `json:"late"`
	LateDate   string           `json:"lateDate"`
	FirstDate  string           `json:"firstDate"`
	LastDate   string           `json:"lastDate"`
	PeakDate   string           `json:"peakDate"`
	PeakTokens int64            `json:"peakTokens"`
	DayTokens  map[string]int64 `json:"dayTokens"`
	NightDates []string         `json:"nightDates"`
	Models     []*ReportGroup   `json:"models,omitempty"`
}
