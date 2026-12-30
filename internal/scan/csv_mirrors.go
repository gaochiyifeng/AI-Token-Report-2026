package scan

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// Magpie can record the same call at the gateway and later recover it from
// an agent's transcript. Keep only a compact, local fingerprint per distinct
// candidate. No session string, response ID or backing CSV row is retained.
type csvMirrors struct {
	rows map[[16]byte]csvMirrorCandidate
}

type csvMirrorCandidate struct {
	index    int
	at       int64
	response [12]byte
	state    uint8
}

const (
	mirrorProxy uint8 = iota
	mirrorLog
	mirrorMatched
	mirrorAmbiguous
)

// Normalize the known gateway suffixes only for matching. The original
// model remains available to the report.
func mirrorModel(model string) string {
	switch model {
	case "deepseek-v4.1-flash-sg", "deepseek-v4.1-flash-free", "deepseek-v41-flash":
		return "deepseek-v4.1-flash"
	case "gemini-4-argon-trial":
		return "gemini-4-argon"
	}
	return model
}

func (p *csvMirrors) observe(index int, at time.Time, agent, model, session, response string, log bool, e ai.Event) {
	session = strings.TrimSpace(session)
	switch strings.ToLower(session) {
	case "", "-", "0", "unknown", "null", "none", "undefined", "n/a":
		return
	}
	if at.IsZero() || agent == "" || agent == "other" || agent == "sdk" || !ai.ValidAgent(agent) ||
		model == "" || model == "unknown" || min(e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning) < 0 ||
		e.Total() <= 0 || e.Reasoning > e.Output || e.Count > 1 {
		return
	}
	// Length prefixes avoid concatenation ambiguities in arbitrary session
	// strings. Counters are the per-call values before daily aggregation.
	var buf [64]byte
	model = mirrorModel(model)
	for i, value := range [...]int64{
		e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning,
		int64(len(agent)), int64(len(model)), int64(len(session)),
	} {
		binary.LittleEndian.PutUint64(buf[i*8:], uint64(value))
	}
	h := sha256.New()
	h.Write(buf[:])
	h.Write([]byte(agent))
	h.Write([]byte(model))
	h.Write([]byte(session))
	var key [16]byte
	copy(key[:], h.Sum(buf[:0]))
	var rid [12]byte
	if response = strings.TrimSpace(response); response != "" {
		sum := sha256.Sum256([]byte(response))
		copy(rid[:], sum[:])
	}
	if p.rows == nil {
		p.rows = make(map[[16]byte]csvMirrorCandidate)
	}
	row, found := p.rows[key]
	if !found {
		row = csvMirrorCandidate{index: index, at: at.UnixNano(), response: rid, state: mirrorProxy}
		if log {
			row.state = mirrorLog
		}
		p.rows[key] = row
		return
	}
	// Require a one-to-one cross-source association across the whole file.
	// A third candidate invalidates an earlier tentative pair, in either
	// file order. Never merge two distinct nonempty upstream response IDs.
	state := mirrorAmbiguous
	if (log && row.state == mirrorProxy) || (!log && row.state == mirrorLog) {
		delay := time.Duration(at.UnixNano() - row.at)
		if !log {
			delay = -delay
		}
		conflict := rid != [12]byte{} && row.response != [12]byte{} && rid != row.response
		if !conflict && delay >= 0 && delay <= 15*time.Minute && index != row.index {
			state = mirrorMatched
			if log {
				row.index = index
			}
		}
	}
	row.state = state
	p.rows[key] = row
}

func (p *csvMirrors) duplicates() map[int]bool {
	result := make(map[int]bool)
	for _, row := range p.rows {
		if row.state == mirrorMatched {
			result[row.index] = true
		}
	}
	return result
}
