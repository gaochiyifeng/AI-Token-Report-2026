package scan

import (
	"encoding/json"
	"fmt"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

type codexUsage struct {
	Input     int64 `json:"input_tokens"`
	Output    int64 `json:"output_tokens"`
	Cached    int64 `json:"cached_input_tokens"`
	Written   int64 `json:"cache_write_input_tokens"`
	Reasoning int64 `json:"reasoning_output_tokens"`
	Total     int64 `json:"total_tokens"`
}

func (u codexUsage) valid() bool {
	return sane(u.Input, u.Output, u.Cached, u.Written, u.Reasoning, u.Total) &&
		u.Cached+u.Written <= u.Input && u.Reasoning <= u.Output && (u.Total == 0 || u.Total == u.Input+u.Output)
}

func (u codexUsage) minus(p codexUsage) codexUsage {
	return codexUsage{
		Input: u.Input - p.Input, Output: u.Output - p.Output,
		Cached: u.Cached - p.Cached, Reasoning: u.Reasoning - p.Reasoning,
		Written: u.Written - p.Written,
	}
}

type codexLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Request   string `json:"request_id"`
	Response  string `json:"response_id"`
	Payload   struct {
		Type     string `json:"type"`
		ID       string `json:"id"`
		Model    string `json:"model"`
		Request  string `json:"request_id"`
		Response string `json:"response_id"`
		Info     *struct {
			Request  string      `json:"request_id"`
			Response string      `json:"response_id"`
			Model    string      `json:"model"`
			Total    *codexUsage `json:"total_token_usage"`
			Last     *codexUsage `json:"last_token_usage"`
		} `json:"info"`
	} `json:"payload"`
}

type codexState struct {
	session, model  string
	previous        *codexUsage
	previousRequest string
	previousAt      string
	previousUsage   codexUsage
	gap             bool
}

func (s *codexState) line(c *collector, line []byte) {
	var row codexLine
	if err := json.Unmarshal(line, &row); err != nil {
		s.gap = true
		c.skip(badRecord)
		return
	}
	p := row.Payload
	switch row.Type {
	case "session_meta":
		if p.ID != "" && p.ID != s.session {
			*s = codexState{session: p.ID}
		}
		s.model = first(p.Model, s.model)
		return
	case "turn_context":
		s.model = p.Model
		return
	case "compacted":
		s.gap = true
		return
	case "event_msg":
		if p.Type == "context_compacted" {
			s.gap = true
		}
		if p.Type != "token_count" || p.Info == nil {
			return
		}
	default:
		return
	}
	request := first(p.Request, p.Info.Request, row.Request)
	response := first(p.Info.Response, p.Response, row.Response)
	if localID(response) == [32]byte{} {
		response = ""
	}
	identity := request
	if identity == "" && response != "" {
		identity = "response/" + response
	}
	u, ok := s.increment(c, p.Info.Total, p.Info.Last, identity)
	if !ok {
		return
	}
	// Cached input and reasoning are subsets in Codex. Output already
	// includes reasoning, and the wire format partitions the input.
	// Keep the old event IDs on re-import. Only disambiguate adjacent
	// same-millisecond requests when a changing cumulative counter proves it.
	var marker string
	if request == "" && response != "" {
		marker = identity
	} else if request == "" && p.Info.Total != nil && s.previousAt == row.Timestamp && s.previousUsage == u {
		marker = fmt.Sprintf("cumulative/%s/%s/%v", s.session, row.Timestamp, *p.Info.Total)
	}
	s.previousAt, s.previousUsage = row.Timestamp, u
	before := len(c.Events)
	c.emit(ai.Event{
		Client: "codex", Model: first(p.Info.Model, p.Model, s.model), At: row.Timestamp,
		Input: u.Input - u.Cached - u.Written, Output: u.Output, CacheRead: u.Cached,
		CacheWrite: u.Written, Reasoning: u.Reasoning,
	}, s.session, request, marker)
	if response != "" && len(c.Events) > before {
		id := c.Events[before].ID
		v := c.proofs[id]
		v.response = localID(response)
		c.proofs[id] = v
	}
}

func (s *codexState) increment(c *collector, total, last *codexUsage, request string) (codexUsage, bool) {
	var none codexUsage
	previous, gap := s.previous, s.gap
	if total != nil && !total.valid() {
		s.gap = true
		c.skip(badRecord)
		return none, false
	}
	if total != nil {
		newRequest := request != "" && s.previousRequest != "" && request != s.previousRequest && last != nil
		if previous != nil && total.minus(*previous) == none && !newRequest {
			// Rate-limit refreshes repeat the last token_count verbatim,
			// even with a new timestamp or after context compaction.
			c.Duplicates++
			return none, false
		}
		s.previous, s.gap, s.previousRequest = total, false, request
		if total.Input+total.Output == 0 {
			return none, false
		}
	} else if last != nil {
		// A later cumulative snapshot would include this last-only event.
		s.previous, s.gap = nil, true
	}
	if last != nil {
		if !last.valid() {
			c.skip(badRecord)
			return none, false
		}
		return *last, last.Input+last.Output > 0
	}
	if total == nil {
		return none, false
	}
	if previous != nil && !gap {
		if delta := total.minus(*previous); delta.valid() && delta.Input+delta.Output > 0 {
			return delta, true
		}
	}
	c.skip("Codex 缺少单次用量，且累计值缺少基线、已重置或不连续，已跳过该次。")
	return none, false
}
