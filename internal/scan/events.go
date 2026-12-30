package scan

import (
	"fmt"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

func first(values ...string) string {
	for _, s := range values {
		if v := strings.TrimSpace(s); v != "" {
			return v
		}
	}
	return ""
}

func sane(values ...int64) bool {
	for _, v := range values {
		if v < 0 || v > 1<<55 {
			return false
		}
	}
	return true
}

// emit uses an upstream request where available. Session IDs and model
// names alone cannot distinguish multiple requests in the same turn.
func (c *collector) emit(e ai.Event, session, request, message string) {
	if !sane(e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning) || e.Reasoning > e.Output || e.Total() > e.TokenLimit() {
		c.skip(badRecord)
		return
	}
	if e.Total() == 0 {
		return
	}
	t, err := time.Parse(time.RFC3339Nano, e.At)
	if err != nil {
		c.skip(badRecord)
		return
	}
	if t.In(beijing).Year() != c.year {
		return
	}
	e.At = t.UTC().Format(time.RFC3339Nano)
	rawModel := e.Model
	e.Model = magpieModel(e.Model)
	if e.Model == "unknown" {
		c.warn("部分记录没有公开型号，已保留用量并隐藏型号。")
	}
	e.Session = ai.Digest("session", e.Client, session)
	e.Request = ai.Digest("request", e.Client, request)
	var alias string
	if msg := strings.TrimSpace(message); msg != "" {
		alias = ai.Digest("event", e.Client, "message\x00"+msg)
	}
	switch {
	case e.Request != "":
		e.ID = ai.Digest("event", e.Client, "request\x00"+e.Request)
	case alias != "":
		e.ID = alias
	default:
		key := fmt.Sprintf("%s\x00%s\x00%d,%d,%d,%d,%d", e.Session, e.At, e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning)
		e.ID = ai.Digest("event", e.Client, key)
		if e.Session == "" {
			c.warn("部分记录缺少请求和会话标识，仅按时间与用量去重。")
		}
	}

	// Claude may emit several assistant blocks for one message. Its first
	// block may not yet carry a request ID or the complete output count.
	i, found := c.seen[e.ID]
	if j, ok := c.seen[alias]; ok && e.Request != "" && c.Events[j].Request != "" && c.Events[j].Request != e.Request {
		// An upstream can reuse a message ID. Independent request IDs win.
		alias = ""
	} else if ok {
		if found && i != j {
			c.skip("同一条记录关联了冲突的请求或消息，已跳过。")
			return
		}
		i, found = j, true
	}
	if !found {
		i = len(c.Events)
		c.Events = append(c.Events, e)
		if e.Model == "unknown" {
			v := c.hint(rawModel, "")
			if v.Key != "" {
				c.Hints[e.ID] = v
			}
		}
	} else {
		c.Duplicates++
		old := &c.Events[i]
		if old.Request == "" && e.Request != "" {
			old.Request, old.ID = e.Request, e.ID
		}
		if old.Session == "" {
			old.Session = e.Session
		}
		if old.Model == "unknown" {
			old.Model = e.Model
		}
		// Only supersede an observation with a complete, monotone update.
		// Combining field-wise maxima could invent tokens that never occurred.
		if dominates(e, *old) {
			old.Input, old.Output = e.Input, e.Output
			old.CacheRead, old.CacheWrite, old.Reasoning = e.CacheRead, e.CacheWrite, e.Reasoning
		} else if !dominates(*old, e) {
			c.warn("部分重复请求的用量互相矛盾，已保留首次完整记录。")
		}
	}
	c.seen[e.ID] = i
	if e.Count == 0 {
		if c.proofs == nil {
			c.proofs = map[string]proof{}
		}
		var response string
		if e.Client == "magpie" && strings.HasPrefix(message, "response\x00") {
			response = strings.TrimPrefix(message, "response\x00")
		}
		if e.Client == "claude" {
			response = message
		}
		if e.Client == "cockpit" || e.Client == "cockpit_session" || e.Client == "ccswitch" || e.Client == "antigravity_tools" {
			session = ""
			// These are database-local row keys. In CC Switch a session
			// import can also carry the original Claude message ID.
			if e.Client == "ccswitch" && strings.HasPrefix(request, "session:msg_") {
				response = strings.TrimPrefix(request, "session:")
			}
			if strings.HasPrefix(request, "codex_session:") {
				if parts := strings.Split(request, ":"); len(parts) == 4 {
					session = parts[2]
				}
			}
			request = ""
		}
		c.proofs[c.Events[i].ID] = evidence(session, request, response)
	}
	if alias != "" {
		c.seen[alias] = i
	}
}

func dominates(a, b ai.Event) bool {
	return a.Input >= b.Input && a.Output >= b.Output && a.CacheRead >= b.CacheRead &&
		a.CacheWrite >= b.CacheWrite && a.Reasoning >= b.Reasoning
}
