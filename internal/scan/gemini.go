package scan

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// Walk only named children of the current os.Root. In particular, never
// recurse through the .gemini directory or project working directories.
func (c *collector) clientDir(root *os.Root, path []string, visit func(*os.Root)) {
	for _, name := range path {
		info, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			c.skip(unreadable)
			return
		}
		if isLink(info) || !info.IsDir() {
			c.skip(unsafePath)
			return
		}
		root, err = root.OpenRoot(name)
		if err != nil {
			c.skip(unreadable)
			return
		}
		defer root.Close()
	}
	visit(root)
}

func (c *collector) clientEntries(root *os.Root) []fs.DirEntry {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		c.skip(unreadable)
	}
	return entries
}

func (c *collector) clientFile(root *os.Root, name string, read func(io.Reader)) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		c.skip(unreadable)
		return
	}
	if isLink(info) || !info.Mode().IsRegular() {
		c.skip(unsafePath)
		return
	}
	f, err := root.Open(name)
	if err != nil {
		c.skip(unreadable)
		return
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) {
		c.skip(unreadable)
		return
	}
	c.Files++
	read(f)
}

func (c *collector) clientLines(r io.Reader, read func([]byte)) {
	b := bufio.NewReaderSize(r, 64<<10)
	var line []byte
	for {
		chunk, err := b.ReadSlice('\n')
		if len(line)+len(chunk) > maxLine {
			c.skip(badRecord)
			for err == bufio.ErrBufferFull {
				_, err = b.ReadSlice('\n')
			}
			line = nil
		} else {
			if err == bufio.ErrBufferFull {
				line = append(line, chunk...)
				continue
			}
			if len(line) > 0 {
				chunk = append(line, chunk...)
			}
			if data := bytes.TrimSpace(bytes.TrimPrefix(chunk, []byte("\xef\xbb\xbf"))); len(data) > 0 {
				read(data)
			}
			line = nil
		}
		if err != nil {
			if err != io.EOF {
				c.skip(unreadable)
			}
			return
		}
	}
}

// Gemini CLI's chatRecordingService stores a message again when its usage
// arrives. An older JSON snapshot or a $set entry can contain the same ID.
type geminiMessage struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Model     string `json:"model"`
	Tokens    *struct {
		Input    *int64 `json:"input"`
		Output   *int64 `json:"output"`
		Cached   int64  `json:"cached"`
		Thoughts int64  `json:"thoughts"`
		Tool     int64  `json:"tool"`
		Total    int64  `json:"total"`
	} `json:"tokens"`
}

type geminiBatch struct {
	Session  string          `json:"sessionId"`
	Messages []geminiMessage `json:"messages"`
}

func (c *collector) geminiCLI(root *os.Root) {
	c.clientDir(root, []string{".gemini", "tmp"}, func(tmp *os.Root) {
		for _, project := range c.clientEntries(tmp) {
			if project.IsDir() || project.Type()&fs.ModeSymlink != 0 {
				c.clientDir(tmp, []string{project.Name(), "chats"}, func(chats *os.Root) {
					c.geminiChats(chats, false)
				})
			}
		}
	})
}

func (c *collector) geminiChats(chats *os.Root, subagent bool) {
	for _, entry := range c.clientEntries(chats) {
		name := entry.Name()
		if !subagent && entry.IsDir() {
			// One extra level for subagents, grouped by parent session.
			c.clientDir(chats, []string{name}, func(sub *os.Root) { c.geminiChats(sub, true) })
			continue
		}
		legacy := strings.HasSuffix(name, ".json")
		if (!strings.HasPrefix(name, "session-") && !subagent) || (!legacy && !strings.HasSuffix(name, ".jsonl")) {
			continue
		}
		c.clientFile(chats, name, func(r io.Reader) { c.readGemini(r, legacy) })
	}
}

func (c *collector) readGemini(r io.Reader, legacy bool) {
	var session string
	measured := false
	accept := func(msg geminiMessage) {
		u := msg.Tokens
		if msg.Type != "gemini" || u == nil {
			return
		}
		if u.Input == nil || u.Output == nil || !sane(*u.Input, *u.Output, u.Cached, u.Thoughts, u.Tool, u.Total) || u.Cached > *u.Input {
			c.skip(badRecord)
			return
		}
		// promptTokenCount includes cached content. Tool prompts and model
		// thoughts are separate from prompt and candidate counts.
		e := ai.Event{Client: "gemini", At: msg.Timestamp, Model: msg.Model,
			Input: *u.Input - u.Cached + u.Tool, Output: *u.Output + u.Thoughts,
			CacheRead: u.Cached, Reasoning: u.Thoughts}
		if u.Total != 0 && e.Total() != u.Total {
			c.skip(badRecord)
			return
		}
		if e.Total() > 0 {
			measured = true
			c.emit(e, session, "", msg.ID)
		}
	}
	parse := func(data []byte) {
		var row struct {
			geminiMessage
			geminiBatch
			Set *geminiBatch `json:"$set"`
		}
		if json.Unmarshal(data, &row) != nil {
			c.skip(badRecord)
			return
		}
		session = first(row.Session, session)
		accept(row.geminiMessage)
		for _, message := range row.Messages {
			accept(message)
		}
		if row.Set != nil {
			session = first(row.Set.Session, session)
			for _, message := range row.Set.Messages {
				accept(message)
			}
		}
	}
	if legacy {
		const limit = 64 << 20
		data, err := io.ReadAll(io.LimitReader(r, limit+1))
		if err != nil {
			c.skip(unreadable)
			return
		}
		if len(data) > limit {
			c.skip("Gemini CLI 有旧版会话文件超过 64 MiB，已跳过。")
			return
		}
		parse(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	} else {
		c.clientLines(r, parse)
	}
	if !measured {
		c.warn("部分 Gemini CLI 会话没有可核实的 Token 计数，未按对话内容估算。")
	}
}
