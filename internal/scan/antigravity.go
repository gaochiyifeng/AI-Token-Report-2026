package scan

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"strconv"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// Read only the canonical plaintext transcript. Other files in the logs
// directory can repeat the same steps. No access to .pb, databases or backups.
func (c *collector) antigravity(root *os.Root) {
	for _, app := range []string{"antigravity", "antigravity-cli", "antigravity-ide"} {
		c.clientDir(root, []string{".gemini", app, "brain"}, func(brain *os.Root) {
			for _, session := range c.clientEntries(brain) {
				if !session.IsDir() && session.Type()&fs.ModeSymlink == 0 {
					continue
				}
				c.clientDir(brain, []string{session.Name(), ".system_generated", "logs"}, func(logs *os.Root) {
					c.clientFile(logs, "transcript.jsonl", func(r io.Reader) {
						c.readAntigravity(r, session.Name())
					})
				})
			}
		})
	}
}

func (c *collector) readAntigravity(r io.Reader, session string) {
	measured := false
	c.clientLines(r, func(line []byte) {
		var row struct {
			Step      *int64 `json:"step_index"`
			Type      string `json:"type"`
			Timestamp string `json:"created_at"`
			Model     string `json:"model"`
			Input     *int64 `json:"input_tokens"`
			CacheRead int64  `json:"cache_read_tokens"`
			Output    *int64 `json:"output_tokens"`
		}
		if json.Unmarshal(line, &row) != nil {
			c.skip(badRecord)
			return
		}
		if row.Type != "PLANNER_RESPONSE" || (row.Input == nil && row.Output == nil && row.CacheRead == 0) {
			return
		}
		if row.Input == nil || row.Output == nil || (row.Step != nil && *row.Step < 0) || !sane(*row.Input, *row.Output, row.CacheRead) {
			c.skip(badRecord)
			return
		}
		// Antigravity records cache reads separately from uncached input.
		e := ai.Event{Client: "antigravity", At: row.Timestamp, Model: row.Model,
			Input: *row.Input, CacheRead: row.CacheRead, Output: *row.Output}
		if e.Total() == 0 {
			return
		}
		measured = true
		var message string
		if row.Step != nil {
			message = session + "\x00" + strconv.FormatInt(*row.Step, 10)
		}
		c.emit(e, session, "", message)
	})
	if !measured {
		c.warn("部分 Antigravity 会话没有可核实的 Token 计数，仅统计带用量的明文响应步骤。")
	}
}
