package scan

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

func (c *collector) clineSessions(root *os.Root) {
	stores := [][]string{{".cline", "data", "tasks"}}
	for _, base := range [][]string{{"AppData", "Roaming"}, {"Library", "Application Support"}, {".config"}} {
		for _, editor := range []string{"Code", "Code - Insiders", "Cursor", "VSCodium", "Windsurf"} {
			stores = append(stores, append(base, editor, "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"))
		}
	}
	for _, store := range append(stores, []string{".cline", "data", "sessions"}) {
		sdk := store[len(store)-1] == "sessions"
		c.clientDir(root, store, func(tasks *os.Root) {
			for _, task := range c.clientEntries(tasks) {
				if !task.IsDir() {
					continue
				}
				c.clientDir(tasks, []string{task.Name()}, func(dir *os.Root) {
					if !sdk {
						c.clientFile(dir, "ui_messages.json", func(r io.Reader) { c.clineMessages(r, task.Name(), false) })
						return
					}
					for _, file := range c.clientEntries(dir) {
						if strings.HasSuffix(file.Name(), ".messages.json") {
							c.clientFile(dir, file.Name(), func(r io.Reader) { c.clineMessages(r, task.Name(), true) })
						}
					}
				})
			}
		})
	}
}

// Stream either a root array (legacy Cline) or a named field. Bound each
// element, including skipped fields. An import marker can follow the array,
// so callers hold only extracted counters until the envelope is validated.
func readUsageArray(r io.Reader, field string, accept func([]byte)) (imported, ok bool) {
	src := &io.LimitedReader{R: r, N: maxLine}
	d := json.NewDecoder(src)
	rows := func() bool {
		for d.More() {
			src.N = maxLine
			var row json.RawMessage
			if d.Decode(&row) != nil || len(row) > maxLine {
				return false
			}
			accept(row)
		}
		end, err := d.Token()
		return err == nil && end == json.Delim(']')
	}
	token, err := d.Token()
	if err != nil {
		return false, false
	}
	switch token {
	case json.Delim('['):
		ok = field == "messages" && rows()
	case json.Delim('{'):
		for d.More() {
			src.N = maxLine
			key, err := d.Token()
			if err != nil {
				return false, false
			}
			if key == field {
				start, err := d.Token()
				if ok || err != nil || start != json.Delim('[') || !rows() {
					return false, false
				}
				ok = true
				continue
			}
			if key == "origin" {
				var origin struct {
					Mode string `json:"mode"`
				}
				if d.Decode(&origin) != nil {
					return false, false
				}
				imported = imported || origin.Mode == "import"
				continue
			}
			var discard json.RawMessage
			if d.Decode(&discard) != nil {
				return false, false
			}
		}
		end, err := d.Token()
		ok = ok && err == nil && end == json.Delim('}')
	}
	_, err = d.Token()
	return imported, ok && err == io.EOF && src.N > 0
}

type clineUsage struct {
	Input  *int64 `json:"tokensIn"`
	Output *int64 `json:"tokensOut"`
	Read   int64  `json:"cacheReads"`
	Write  int64  `json:"cacheWrites"`
	Model  string `json:"modelId"`
}

type clineRecord struct {
	TS        int64  `json:"ts"`
	CreatedAt int64  `json:"createdAt"`
	Type      string `json:"type"`
	Say       string `json:"say"`
	Role      string `json:"role"`
	Model     string `json:"modelId"`
	ModelInfo struct {
		ID    string `json:"id"`
		Model string `json:"modelId"`
	} `json:"modelInfo"`
	Metadata struct {
		DisplayOnly bool `json:"displayOnly"`
	} `json:"metadata"`
	Metrics *struct {
		Input  *int64 `json:"inputTokens"`
		Output *int64 `json:"outputTokens"`
		Read   int64  `json:"cacheReadTokens"`
		Write  int64  `json:"cacheWriteTokens"`
	} `json:"metrics"`
}

func (c *collector) clineMessages(r io.Reader, session string, sdk bool) {
	var records []ai.Event
	var pending *ai.Event
	flush := func() {
		if pending != nil && pending.Total() != 0 {
			records = append(records, *pending)
		}
		pending = nil
	}
	imported, ok := readUsageArray(r, "messages", func(raw []byte) {
		var row clineRecord
		if json.Unmarshal(raw, &row) != nil {
			c.skip(badRecord)
			return
		}
		ts := row.TS
		if ts == 0 {
			ts = row.CreatedAt
		}
		e := ai.Event{Client: "cline", Model: first(row.ModelInfo.ID, row.ModelInfo.Model, row.Model)}
		if ts > 0 {
			e.At = time.UnixMilli(ts).UTC().Format(time.RFC3339Nano)
		}
		if sdk {
			u := row.Metrics
			if row.Role != "assistant" || u == nil || row.Metadata.DisplayOnly {
				return
			}
			// SDK inputTokens includes both read and write caches.
			if u.Input == nil || u.Output == nil || !sane(*u.Input, *u.Output, u.Read, u.Write) || u.Read+u.Write > *u.Input {
				c.skip(badRecord)
				return
			}
			e.Input, e.Output = *u.Input-u.Read-u.Write, *u.Output
			e.CacheRead, e.CacheWrite = u.Read, u.Write
			records = append(records, e)
			return
		}
		if row.Type != "say" {
			return
		}
		switch row.Say {
		case "api_req_started":
			flush()
			pending = &e
		case "api_req_finished":
			if pending == nil {
				pending = &e
			}
			defer flush()
		case "subagent_usage", "deleted_api_reqs":
			c.warn("Cline 部分汇总没有独立调用明细，已跳过，避免重复计入。")
			return
		default:
			return
		}
		// Classic tokensIn is already disjoint from cacheReads/cacheWrites.
		var info struct {
			Text string `json:"text"`
		}
		var u clineUsage
		if json.Unmarshal(raw, &info) != nil || (info.Text != "" && json.Unmarshal([]byte(info.Text), &u) != nil) {
			c.skip(badRecord)
			return
		}
		pending.Model = first(u.Model, e.Model, pending.Model)
		if u.Input == nil && u.Output == nil {
			return
		}
		if u.Input == nil || u.Output == nil || !sane(*u.Input, *u.Output, u.Read, u.Write) {
			c.skip(badRecord)
			return
		}
		pending.Input, pending.Output = *u.Input, *u.Output
		pending.CacheRead, pending.CacheWrite = u.Read, u.Write
	})
	flush()
	switch {
	case !ok:
		c.skip(badRecord)
	case imported:
		c.warn("已忽略 Cline 从其他客户端导入的会话，避免再次计算。")
	default:
		copies := journalCopies{}
		for _, e := range records {
			c.emit(e, session, "", copies.key(e, session))
		}
	}
}
