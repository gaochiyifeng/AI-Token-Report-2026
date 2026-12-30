package scan

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// Magpie's proxy ledger is separate from the originating agent's log. Read
// this exact file only. Never walk sibling configs, backups or routing data.
func (c *collector) magpie(root *os.Root) {
	for _, part := range []string{".config", "magpie", "usage.jsonl"} {
		info, err := root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			c.skip(unreadable)
			return
		}
		file := part == "usage.jsonl"
		if isLink(info) || (file && !info.Mode().IsRegular()) || (!file && !info.IsDir()) {
			c.skip(unsafePath)
			return
		}
		if !file {
			root, err = root.OpenRoot(part)
			if err != nil {
				c.skip(unreadable)
				return
			}
			defer root.Close()
			if actual, err := root.Stat("."); err != nil || !os.SameFile(info, actual) {
				c.skip(unsafePath)
				return
			}
			continue
		}
		f, err := root.Open(part)
		if err != nil {
			c.skip(unreadable)
			return
		}
		defer f.Close()
		if actual, err := f.Stat(); err != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() {
			c.skip(unsafePath)
			return
		}
		c.Files++
		c.readMagpie(f)
	}
}

func (c *collector) readMagpie(r io.Reader) {
	// Usage records are small. Discard an oversized line without losing the
	// rest of the ledger, including when its last line has no trailing LF.
	b := bufio.NewReaderSize(r, 1<<20)
	occurrences := make(map[string]int)
	for {
		line, err := b.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			c.skip(badRecord)
			for err == bufio.ErrBufferFull {
				_, err = b.ReadSlice('\n')
			}
			line = nil
		}
		if err != nil && err != io.EOF {
			c.skip(unreadable)
			return
		}
		if line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))); len(line) > 0 {
			c.magpieLine(line, occurrences)
		}
		if err == io.EOF {
			return
		}
	}
}

func (c *collector) magpieLine(line []byte, occurrences map[string]int) {
	// Only public software labels leave the scanner. Never forward provider
	// aliases, endpoints, account names, error strings or raw identifiers.
	var row struct {
		Agent           string          `json:"agent"`
		App             string          `json:"app"`
		Client          string          `json:"client"`
		Platform        string          `json:"platform"`
		Channel         string          `json:"channel"`
		Provider        string          `json:"provider"`
		SessionProvider string          `json:"session_provider"`
		At              string          `json:"t"`
		Model           string          `json:"model"`
		ModelID         string          `json:"model_id"`
		Served          string          `json:"served"`
		ServedModel     string          `json:"served_model"`
		Response        string          `json:"response_id"`
		NativeSession   string          `json:"native_session"`
		Session         string          `json:"session"`
		Status          int             `json:"status"`
		Duration        json.RawMessage `json:"ms"`
		Unknown         bool            `json:"usage_unknown"`
		Input           int64           `json:"in"`
		Output          int64           `json:"out"`
		Read            int64           `json:"cache_read"`
		Write           int64           `json:"cache_write"`
		Reasoning       int64           `json:"reasoning"`
	}
	if err := json.Unmarshal(line, &row); err != nil {
		c.skip(badRecord)
		return
	}
	if !row.Unknown && row.Input == 0 && row.Output == 0 && row.Read == 0 && row.Write == 0 && row.Reasoning == 0 {
		return
	}
	t, err := time.Parse(time.RFC3339Nano, row.At)
	if err != nil {
		c.skip(badRecord)
		return
	}
	if t.In(beijing).Year() != c.year {
		return
	}
	if row.Unknown {
		c.skip("Magpie 有用量未知的记录，未按估计值计入。")
		return
	}
	requested := first(row.Model, row.ModelID)
	served := first(row.Served, row.ServedModel)
	model := magpieModel(served, requested)
	if row.Reasoning > row.Output && row.Output >= 0 {
		row.Reasoning = 0
		c.warn("Magpie 有推理明细超过输出的记录，已保留实际输入、缓存和输出。")
	}
	// The proxy reports non-cached input separately. Reasoning belongs
	// to output. Even a cancelled stream can have measured upstream usage.
	e := ai.Event{
		Agent: magpieAgent(first(row.Agent, row.App, row.Client)), Channel: magpieChannel(row.Platform, row.Channel, row.Provider, row.SessionProvider),
		Client: "magpie", Model: model, At: t.UTC().Format(time.RFC3339Nano),
		Input: row.Input, Output: row.Output, CacheRead: row.Read,
		CacheWrite: row.Write, Reasoning: row.Reasoning,
	}
	if row.Status != 0 && (row.Status < 200 || row.Status >= 300) {
		c.warn("Magpie 包含有实际用量的非成功请求，计入代理用量。")
	}
	session := first(row.NativeSession, row.Session)
	var message string
	if id := strings.TrimSpace(row.Response); localID(id) != [32]byte{} {
		message = "response\x00" + id
	} else {
		// No upstream ID: preserve separate calls, even for identical counters
		// in the same instant. Occurrence order is stable on repeated imports.
		key := ai.Digest("usage", e.Client, fmt.Sprintf("%s\x00%s\x00%s\x00%d,%d,%d,%d,%d",
			session, e.At, model, e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning))
		occurrences[key]++
		message = fmt.Sprintf("unidentified\x00%s\x00%d", key, occurrences[key])
		c.warn("Magpie 部分用量缺少响应标识。仅在其他证据充分时合并跨软件记录。")
	}
	if model == "unknown" {
		// emit sanitizes this again and creates a distinct local hint for
		// each private route. The original label never enters the result.
		e.Model = first(served, requested)
	}
	c.emit(e, session, "", message)
	if i, ok := c.seen[ai.Digest("event", e.Client, "message\x00"+message)]; ok {
		id := c.Events[i].ID
		p := c.proofs[id]
		_ = json.Unmarshal(row.Duration, &p.duration)
		p.requested = magpieModel(requested)
		c.proofs[id] = p
	}
}
