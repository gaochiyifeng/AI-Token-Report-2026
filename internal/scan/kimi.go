package scan

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// Both Kimi and Grok use sessions/<encoded project>/<session>. Never
// follow a project path obtained from a log or from a configuration file.
func (c *collector) projectSessions(root *os.Root, folder string, visit func(*os.Root, string)) {
	c.clientDir(root, []string{folder, "sessions"}, func(projects *os.Root) {
		for _, project := range c.clientEntries(projects) {
			if !project.IsDir() {
				continue
			}
			c.clientDir(projects, []string{project.Name()}, func(sessions *os.Root) {
				for _, session := range c.clientEntries(sessions) {
					if session.IsDir() {
						c.clientDir(sessions, []string{session.Name()}, func(dir *os.Root) {
							visit(dir, session.Name())
						})
					}
				}
			})
		}
	})
}

// An agent may clone a whole journal when forking a session. Where the
// source has no stable request ID, match each occurrence only once per file.
type journalCopies map[[32]byte]int

func (j journalCopies) key(e ai.Event, scope string) string {
	key := localID(fmt.Sprintf("%s\x00%s\x00%d,%d,%d,%d,%d,%d", scope, e.At,
		e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning, e.Count))
	j[key]++
	return fmt.Sprintf("copy:%x:%d", key, j[key])
}

func (c *collector) kimiSession(dir *os.Root, session string) {
	// The Python CLI mirrors child events in the main wire journal. Kimi
	// Code writes an independent usage.record in each agent's own journal.
	c.clientFile(dir, "wire.jsonl", func(r io.Reader) { c.kimiWire(r, session, "main") })
	c.clientDir(dir, []string{"agents"}, func(agents *os.Root) {
		for _, agent := range c.clientEntries(agents) {
			if agent.IsDir() {
				c.clientDir(agents, []string{agent.Name()}, func(d *os.Root) {
					c.clientFile(d, "wire.jsonl", func(r io.Reader) { c.kimiWire(r, session, agent.Name()) })
				})
			}
		}
	})
}

type kimiEnvelope struct {
	Type    string `json:"type"`
	Payload struct {
		Event     json.RawMessage `json:"event"`
		MessageID string          `json:"message_id"`
		Model     string          `json:"model"`
		Usage     *struct {
			Input  *int64 `json:"input_other"`
			Output *int64 `json:"output"`
			Read   int64  `json:"input_cache_read"`
			Write  int64  `json:"input_cache_creation"`
		} `json:"token_usage"`
	} `json:"payload"`
}

func (c *collector) kimiWire(r io.Reader, session, agent string) {
	copies := journalCopies{}
	c.clientLines(r, func(line []byte) {
		var header struct {
			Type    string          `json:"type"`
			Message json.RawMessage `json:"message"`
		}
		if json.Unmarshal(line, &header) != nil {
			c.skip(badRecord)
			return
		}
		e := ai.Event{Client: "kimi"}
		var id string
		switch {
		case header.Type == "usage.record":
			var row struct {
				Time  int64  `json:"time"`
				Model string `json:"model"`
				Usage struct {
					Input  *int64 `json:"inputOther"`
					Output *int64 `json:"output"`
					Read   int64  `json:"inputCacheRead"`
					Write  int64  `json:"inputCacheCreation"`
					Source string `json:"source"`
				} `json:"usage"`
			}
			if json.Unmarshal(line, &row) != nil || row.Time <= 0 || row.Usage.Input == nil || row.Usage.Output == nil {
				c.skip(badRecord)
				return
			}
			u := row.Usage
			if u.Source != "" && u.Source != "remote" {
				c.skip("Kimi Code 有估算或不完整的用量，已跳过。")
				return
			}
			e.At, e.Model = time.UnixMilli(row.Time).UTC().Format(time.RFC3339Nano), row.Model
			e.Input, e.Output, e.CacheRead, e.CacheWrite = *u.Input, *u.Output, u.Read, u.Write
		case header.Type == "" && len(header.Message) > 0:
			var legacy struct {
				Time json.Number `json:"timestamp"`
			}
			raw := header.Message
			var msg kimiEnvelope
			for depth := 0; ; depth++ {
				msg = kimiEnvelope{}
				if depth > 12 || json.Unmarshal(raw, &msg) != nil {
					c.skip(badRecord)
					return
				}
				if msg.Type != "SubagentEvent" {
					break
				}
				raw = msg.Payload.Event
			}
			u := msg.Payload.Usage
			if msg.Type != "StatusUpdate" || u == nil {
				return
			}
			if json.Unmarshal(line, &legacy) != nil || u.Input == nil || u.Output == nil {
				c.skip(badRecord)
				return
			}
			ts, err := strconv.ParseFloat(legacy.Time.String(), 64)
			if err != nil || ts <= 0 || ts >= 253402300800 {
				c.skip(badRecord)
				return
			}
			secs, fraction := math.Modf(ts)
			e.At = time.Unix(int64(secs), int64(math.Round(fraction*1e9))).UTC().Format(time.RFC3339Nano)
			e.Model, id = msg.Payload.Model, msg.Payload.MessageID
			e.Input, e.Output, e.CacheRead, e.CacheWrite = *u.Input, *u.Output, u.Read, u.Write
		default:
			// Do not count step.end or turn summaries a second time.
			return
		}
		if id == "" {
			id = copies.key(e, agent+"\x00"+e.Model)
		}
		c.emit(e, session, "", id)
	})
}
