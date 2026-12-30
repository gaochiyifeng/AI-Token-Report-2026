package scan

import (
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strconv"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// xAI Grok Build's SessionUsageFile contains a cumulative session object
// alongside turn deltas. The latter already include subagent calls.
type grokCounters struct {
	Input      int64 `json:"inputTokens"`
	Output     int64 `json:"outputTokens"`
	Read       int64 `json:"cachedReadTokens"`
	Write      int64 `json:"cacheCreationTokens"`
	Reasoning  int64 `json:"reasoningTokens"`
	Total      int64 `json:"totalTokens"`
	Calls      int64 `json:"modelCalls"`
	Incomplete bool  `json:"usageIsIncomplete"`
}

func (u grokCounters) event(at, model string) (ai.Event, bool) {
	if !sane(u.Input, u.Output, u.Read, u.Write, u.Reasoning, u.Total) ||
		u.Calls < 1 || u.Calls > 10_000_000 || u.Read+u.Write > u.Input || u.Reasoning > u.Output ||
		(u.Total != 0 && u.Total != u.Input+u.Output) {
		return ai.Event{}, false
	}
	e := ai.Event{Client: "grok", Model: model, At: at, Input: u.Input - u.Read - u.Write,
		Output: u.Output, CacheRead: u.Read, CacheWrite: u.Write, Reasoning: u.Reasoning}
	if u.Calls > 1 {
		e.Count = u.Calls
	}
	return e, e.Total() > 0 && e.Total() <= e.TokenLimit()
}

func (c *collector) grokUsage(r io.Reader, session string) {
	type record struct {
		e    ai.Event
		turn uint32
	}
	var records []record
	_, ok := readUsageArray(r, "turns", func(raw []byte) {
		var turn struct {
			grokCounters
			Number  *uint32                 `json:"turnNumber"`
			EndedAt string                  `json:"endedAt"`
			Primary string                  `json:"primaryModelId"`
			Models  map[string]grokCounters `json:"modelUsage"`
		}
		if json.Unmarshal(raw, &turn) != nil || turn.Number == nil {
			c.skip(badRecord)
			return
		}
		if turn.Calls == 0 && turn.Total == 0 && turn.Input == 0 && turn.Output == 0 && len(turn.Models) == 0 {
			return
		}
		t, err := time.Parse(time.RFC3339Nano, turn.EndedAt)
		if err != nil {
			c.skip(badRecord)
			return
		}
		if t.In(beijing).Year() != c.year {
			return
		}
		at := t.UTC().Format(time.RFC3339Nano)
		if turn.Incomplete {
			c.warn("Grok Build 有未完成的用量记录，仅计入已报告的部分。")
		}
		if len(turn.Models) == 0 {
			turn.Models = map[string]grokCounters{turn.Primary: turn.grokCounters}
		}
		// Every per-model row must reconcile with the turn before it can
		// replace the parent summary. Never attribute other models' calls
		// to primaryModelId when a breakdown exists.
		start := len(records)
		var in, out, calls int64
		for _, model := range slices.Sorted(maps.Keys(turn.Models)) {
			e, valid := turn.Models[model].event(at, model)
			if !valid {
				records = records[:start]
				c.skip(badRecord)
				return
			}
			in += e.Input + e.CacheRead + e.CacheWrite
			out += e.Output
			calls += e.Requests()
			records = append(records, record{e, *turn.Number})
		}
		if calls != turn.Calls || in != turn.Input || out != turn.Output || (turn.Total != 0 && in+out != turn.Total) {
			records = records[:start]
			c.skip(badRecord)
		}
	})
	if !ok {
		c.skip("Grok Build 未找到完整的逐轮记录，已忽略会话累计值。")
		return
	}
	copies := journalCopies{}
	for _, row := range records {
		if row.e.Count > 1 {
			c.warn("Grok Build 部分轮次只提供多次调用合计，已保留原请求数，无法与网关逐笔去重。")
		}
		// Forked copies of usage.json change the session ID but retain
		// the original turn number, end time, model, and counters.
		key := copies.key(row.e, strconv.FormatUint(uint64(row.turn), 10)+"\x00"+row.e.Model)
		c.emit(row.e, session, "", key)
	}
}
