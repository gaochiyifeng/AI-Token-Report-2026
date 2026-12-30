package scan

import (
	"encoding/json"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

type claudeLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Session   string `json:"sessionId"`
	Request   string `json:"requestId"`
	RequestID string `json:"request_id"`
	Message   struct {
		ID        string `json:"id"`
		RequestID string `json:"request_id"`
		Model     string `json:"model"`
		Usage     *struct {
			Input      int64  `json:"input_tokens"`
			Output     int64  `json:"output_tokens"`
			Reasoning  int64  `json:"reasoning_output_tokens"`
			CacheRead  int64  `json:"cache_read_input_tokens"`
			CacheWrite *int64 `json:"cache_creation_input_tokens"`
			Creation   struct {
				FiveMinutes int64 `json:"ephemeral_5m_input_tokens"`
				OneHour     int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
}

func (c *collector) claude(line []byte, fileSession string) {
	var row claudeLine
	if err := json.Unmarshal(line, &row); err != nil {
		c.skip(badRecord)
		return
	}
	u := row.Message.Usage
	if row.Type != "assistant" || u == nil {
		return
	}
	// Anthropic reports ordinary input separately from cache reads/writes.
	// The duration breakdown is a fallback, never another set of tokens.
	var writes int64
	if u.CacheWrite != nil {
		writes = *u.CacheWrite
	} else if sane(u.Creation.FiveMinutes, u.Creation.OneHour) {
		writes = u.Creation.FiveMinutes + u.Creation.OneHour
	} else {
		c.skip(badRecord)
		return
	}
	c.emit(ai.Event{
		Client: "claude", Model: row.Message.Model, At: row.Timestamp,
		Input: u.Input, Output: u.Output, Reasoning: u.Reasoning, CacheRead: u.CacheRead, CacheWrite: writes,
	}, first(row.Session, fileSession), first(row.Request, row.RequestID, row.Message.RequestID), row.Message.ID)
}
