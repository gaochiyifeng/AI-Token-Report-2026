package scan

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
	"github.com/klauspost/compress/zstd"
)

// Only visit the documented default stores. Never use arbitrary configured
// workspace paths, decompress to disk or query transcript/metadata columns.
func (c *collector) nativeAgents(root *os.Root, selected map[string]bool) {
	if selected["kimi"] {
		c.projectSessions(root, ".kimi", c.kimiSession)
		c.projectSessions(root, ".kimi-code", c.kimiSession)
	}
	if selected["cline"] {
		c.clineSessions(root)
	}
	if selected["grok"] {
		c.projectSessions(root, ".grok", func(dir *os.Root, session string) {
			c.clientFile(dir, "usage.json", func(r io.Reader) { c.grokUsage(r, session) })
		})
	}
	if selected["workbuddy"] {
		c.buddyProjects(root, "workbuddy", ".workbuddy")
		c.buddyProjects(root, "workbuddy", ".workbuddy-ai")
	}
	if selected["codebuddy"] {
		c.buddyProjects(root, "codebuddy", ".codebuddy")
	}
	if selected["pi"] {
		c.clientDir(root, []string{".pi", "agent", "sessions"}, func(sessions *os.Root) {
			for _, project := range c.clientEntries(sessions) {
				if !project.IsDir() {
					continue
				}
				c.clientDir(sessions, []string{project.Name()}, func(dir *os.Root) {
					for _, file := range c.clientEntries(dir) {
						if strings.HasSuffix(file.Name(), ".jsonl") {
							c.clientFile(dir, file.Name(), c.readPiSession)
						}
					}
				})
			}
		})
	}
	if selected["zcode"] {
		c.readDatabase(root, usageDB{client: "zcode", label: "ZCode CLI", directory: ".zcode/cli/db", file: "db.sqlite"})
	}
	if selected["dsh"] {
		start := len(c.Events)
		c.readDatabase(root, usageDB{client: "dsh", label: "DeepSeek Harness", directory: ".dsh/sessions/.segments", file: "sessions.sqlite"})
		// SQLite imports old JSONL sessions lazily, retaining the original.
		// Do not count a migrated session twice or drop unmigrated sessions.
		inDB := map[string]bool{}
		for _, e := range c.Events[start:] {
			inDB[e.Session] = true
		}
		c.clientDir(root, []string{".dsh", "sessions"}, func(sessions *os.Root) {
			for _, p := range c.clientEntries(sessions) {
				if !p.IsDir() || p.Name() == ".segments" {
					continue
				}
				c.clientDir(sessions, []string{p.Name()}, func(project *os.Root) {
					for _, s := range c.clientEntries(project) {
						if s.IsDir() {
							c.clientDir(project, []string{s.Name()}, func(dir *os.Root) {
								c.dshGeneration(dir, inDB)
							})
						}
					}
				})
			}
		})
	}
}

func (c *collector) buddyProjects(root *os.Root, client, folder string) {
	read := func(dir *os.Root, name string) {
		if !strings.HasSuffix(name, ".jsonl") {
			return
		}
		c.clientFile(dir, name, func(r io.Reader) {
			c.clientLines(r, func(line []byte) { c.buddyLine(client, line) })
		})
	}
	c.clientDir(root, []string{folder, "projects"}, func(projects *os.Root) {
		for _, p := range c.clientEntries(projects) {
			if !p.IsDir() {
				continue
			}
			c.clientDir(projects, []string{p.Name()}, func(project *os.Root) {
				for _, entry := range c.clientEntries(project) {
					if !entry.IsDir() {
						read(project, entry.Name())
						continue
					}
					c.clientDir(project, []string{entry.Name(), "subagents"}, func(sub *os.Root) {
						for _, f := range c.clientEntries(sub) {
							read(sub, f.Name())
						}
					})
				}
			})
		}
	})
}

// WorkBuddy and CodeBuddy have two measurements of the same step.
// Read the provider counters first, falling back to the normalized values.
type buddyRaw struct {
	Prompt        *int64 `json:"prompt_tokens"`
	Completion    *int64 `json:"completion_tokens"`
	Hit           int64  `json:"prompt_cache_hit_tokens"`
	Read          int64  `json:"cache_read_input_tokens"`
	Cached        int64  `json:"cached_tokens"`
	Write         int64  `json:"cache_creation_input_tokens"`
	Creation      int64  `json:"prompt_cache_write_tokens"`
	Thinking      int64  `json:"completion_thinking_tokens"`
	PromptDetails struct {
		Cached int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	OutputDetails struct {
		Reasoning int64 `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}
type buddyUsage struct {
	Input        *int64 `json:"inputTokens"`
	Output       *int64 `json:"outputTokens"`
	InputDetails []struct {
		Cached int64 `json:"cached_tokens"`
	} `json:"inputTokensDetails"`
	OutputDetails []struct {
		Reasoning int64 `json:"reasoning_tokens"`
	} `json:"outputTokensDetails"`
	In    *int64 `json:"input_tokens"`
	Out   *int64 `json:"output_tokens"`
	Read  int64  `json:"cache_read_input_tokens"`
	Write int64  `json:"cache_creation_input_tokens"`
	Total int64  `json:"total_tokens"`
}

func (c *collector) buddyLine(client string, line []byte) {
	var row struct {
		ID      string          `json:"id"`
		Session string          `json:"sessionId"`
		Type    string          `json:"type"`
		Role    string          `json:"role"`
		At      json.RawMessage `json:"timestamp"`
		Data    struct {
			Model        string      `json:"model"`
			RequestModel string      `json:"requestModelId"`
			MessageID    string      `json:"messageId"`
			Step         *int64      `json:"stepSeq"`
			Raw          *buddyRaw   `json:"rawUsage"`
			Usage        *buddyUsage `json:"usage"`
		} `json:"providerData"`
		Message struct {
			ID    string      `json:"id"`
			Role  string      `json:"role"`
			Model string      `json:"model"`
			Usage *buddyUsage `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &row) != nil {
		c.skip(badRecord)
		return
	}
	if row.Role == "user" || row.Message.Role == "user" {
		return
	}
	switch row.Type {
	case "message":
		if row.Role != "assistant" && row.Message.Role != "assistant" {
			return
		}
	case "assistant", "function_call":
	default:
		return
	}
	d := row.Data
	u := d.Usage
	if u == nil {
		u = row.Message.Usage
	}
	e := ai.Event{Client: client, Model: magpieModel(strings.TrimPrefix(d.Model, "custom-local:"), row.Message.Model, strings.TrimPrefix(d.RequestModel, "custom-local:"))}
	raw := d.Raw
	inclusive := true
	switch {
	case raw != nil && raw.Prompt != nil && raw.Completion != nil:
		e.Input, e.Output = *raw.Prompt, *raw.Completion
		e.CacheRead = max(raw.Hit, raw.Read, raw.Cached, raw.PromptDetails.Cached)
		e.CacheWrite = max(raw.Write, raw.Creation)
		e.Reasoning = max(raw.Thinking, raw.OutputDetails.Reasoning)
	case u != nil && u.Input != nil && u.Output != nil:
		e.Input, e.Output = *u.Input, *u.Output
		for _, v := range u.InputDetails {
			if !sane(v.Cached) || v.Cached > e.TokenLimit()-e.CacheRead {
				c.skip(badRecord)
				return
			}
			e.CacheRead += v.Cached
		}
		for _, v := range u.OutputDetails {
			if !sane(v.Reasoning) || v.Reasoning > e.TokenLimit()-e.Reasoning {
				c.skip(badRecord)
				return
			}
			e.Reasoning += v.Reasoning
		}
	case u != nil && u.In != nil && u.Out != nil:
		e.Input, e.Output, e.CacheRead, e.CacheWrite = *u.In, *u.Out, u.Read, u.Write
		if !sane(e.Input, e.Output, e.CacheRead, e.CacheWrite, u.Total) {
			c.skip(badRecord)
			return
		}
		// CodeBuddy CLI's Anthropic-style assistant message reports fresh
		// input separately. A provider total can also disambiguate a row.
		inclusive = !(client == "codebuddy" && row.Type == "assistant")
		if u.Total > 0 {
			if u.Total == e.Total() {
				inclusive = false
			} else if u.Total == e.Input+e.Output {
				inclusive = true
			} else {
				c.skip(badRecord)
				return
			}
		}
	default:
		return
	}
	if inclusive {
		if !sane(e.Input, e.CacheRead, e.CacheWrite) || e.CacheRead+e.CacheWrite > e.Input {
			c.skip(badRecord)
			return
		}
		e.Input -= e.CacheRead + e.CacheWrite
	}
	if len(row.At) > 0 && row.At[0] == '"' {
		if json.Unmarshal(row.At, &e.At) != nil {
			c.skip(badRecord)
			return
		}
	} else {
		var ms int64
		if json.Unmarshal(row.At, &ms) != nil || ms <= 0 {
			c.skip(badRecord)
			return
		}
		e.At = time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
	}
	// A conversation request can span many calls. CodeBuddy's step id or
	// WorkBuddy's individual event id preserves those distinct calls.
	key := first(row.ID, row.Message.ID, d.MessageID)
	if client == "codebuddy" && d.MessageID != "" && d.Step != nil {
		key = d.MessageID + "\x00" + strconv.FormatInt(*d.Step, 10)
	}
	if key == "" {
		c.skip(badRecord)
		return
	}
	c.emit(e, row.Session, "", row.Session+"\x00"+key)
}

// Pi session-format.md and message-types.md: input excludes cache tokens,
// output contains reasoning and cacheWrite already contains cacheWrite1h.
type piUsage struct {
	Input      *int64 `json:"input"`
	Output     *int64 `json:"output"`
	CacheRead  int64  `json:"cacheRead"`
	CacheWrite int64  `json:"cacheWrite"`
	Reasoning  int64  `json:"reasoning"`
	Total      int64  `json:"totalTokens"`
}

func (c *collector) readPiSession(r io.Reader) {
	var session string
	c.clientLines(r, func(line []byte) {
		var row struct {
			Type      string   `json:"type"`
			ID        string   `json:"id"`
			Timestamp string   `json:"timestamp"`
			Model     string   `json:"model"`
			Usage     *piUsage `json:"usage"`
			Message   struct {
				Role          string   `json:"role"`
				Model         string   `json:"model"`
				ResponseModel string   `json:"responseModel"`
				ResponseID    string   `json:"responseId"`
				Timestamp     int64    `json:"timestamp"`
				Usage         *piUsage `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &row) != nil {
			c.skip(badRecord)
			return
		}
		u, model, at := row.Usage, magpieModel(row.Model), row.Timestamp
		var response string
		switch row.Type {
		case "session":
			session = row.ID
			return
		case "message":
			m := row.Message
			if m.Role != "assistant" && m.Role != "toolResult" {
				return
			}
			u, model, response = m.Usage, magpieModel(m.ResponseModel, m.Model), m.ResponseID
			if m.Timestamp > 0 {
				at = time.UnixMilli(m.Timestamp).UTC().Format(time.RFC3339Nano)
			}
		case "usage", "compaction", "branch_summary":
			// Only explicit usage counts, never the context size tokensBefore.
		default:
			return
		}
		if u == nil {
			return
		}
		if u.Input == nil || u.Output == nil || !sane(*u.Input, *u.Output, u.CacheRead, u.CacheWrite, u.Reasoning, u.Total) {
			c.skip(badRecord)
			return
		}
		e := ai.Event{Client: "pi", At: at, Model: model, Input: *u.Input, Output: *u.Output, CacheRead: u.CacheRead, CacheWrite: u.CacheWrite, Reasoning: u.Reasoning}
		if u.Total != 0 && u.Total != e.Total() {
			c.skip(badRecord)
			return
		}
		// Pi copies earlier entries when forking a session. The entry id
		// alone is short, so include its timestamp when no response exists.
		var key string
		if response != "" {
			key = "response\x00" + response
		} else if row.ID != "" {
			key = "entry\x00" + row.ID + "\x00" + at
		}
		c.emit(e, session, "", key)
	})
}

// ZCode CLI stores one model_usage row per attempt. DSH's session_llm_calls
// view can repeat inherited history across forks, so use its physical table
// and each session's own, non-inherited segment instead.
func (c *collector) nativeAgentRows(ctx context.Context, db *sql.DB, client string) error {
	var query string
	var tables []string
	switch client {
	case "zcode":
		tables = []string{"model_usage"}
		query = `SELECT id, session_id, started_at, model_id, input_tokens, output_tokens,
			coalesce(cache_read_input_tokens,0), coalesce(cache_creation_input_tokens,0),
			coalesce(reasoning_tokens,0), coalesce(provider_total_tokens,0), coalesce(computed_total_tokens,0)
			FROM model_usage`
	case "dsh":
		tables = []string{"llm_calls", "sessions"}
		query = `SELECT l.seq, s.session_id, l.time, l.model, l.input_tokens, l.output_tokens,
			coalesce(l.cache_read_tokens,0), coalesce(l.cache_write_tokens,0), coalesce(l.reasoning_tokens,0), 0, 0
			FROM llm_calls l JOIN sessions s ON l.segment_id=s.head_segment_id WHERE l.seq>=s.inherited_count`
	default:
		return errors.New("unsupported ledger")
	}
	for _, name := range tables {
		var typ string
		if err := db.QueryRowContext(ctx, `SELECT type FROM pragma_table_list WHERE schema='main' AND name=?`, name).Scan(&typ); err != nil || typ != "table" {
			return errors.New("unexpected usage schema")
		}
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key, session, model string
		var t, provider, total int64
		e := ai.Event{Client: client}
		if err = rows.Scan(&key, &session, &t, &model, &e.Input, &e.Output, &e.CacheRead, &e.CacheWrite, &e.Reasoning, &provider, &total); err != nil ||
			key == "" || session == "" || t <= 0 || !sane(e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning, provider, total) {
			c.skip(badRecord)
			continue
		}
		e.At = time.UnixMilli(t).UTC().Format(time.RFC3339Nano)
		e.Model = magpieModel(model)
		if client == "zcode" {
			// AI SDK v6 input includes caches. Earlier rows have separate
			// counters, distinguishable by an exact matching recorded total.
			cache := e.CacheRead + e.CacheWrite
			if cache > 0 && e.Input > 0 {
				if provider > 0 {
					total = provider
				}
				switch {
				case total == e.Total():
				case cache <= e.Input:
					e.Input -= cache
				default:
					c.skip(badRecord)
					continue
				}
			}
		}
		c.emit(e, session, "", session+"\x00"+key)
	}
	return rows.Err()
}

// DeepSeek Harness JSONL artifacts retain earlier generations. Only the
// highest canonical generation represents the active session.
var dshFile = regexp.MustCompile(`^session(?:\.v([1-9][0-9]{0,5}))?\.jsonl(\.zstd)?$`)

func (c *collector) dshGeneration(dir *os.Root, inDB map[string]bool) {
	version, name := -1, ""
	for _, entry := range c.clientEntries(dir) {
		m := dshFile.FindStringSubmatch(entry.Name())
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if n > version || (n == version && m[2] != "") {
			version, name = n, entry.Name()
		}
	}
	if version < 0 {
		return
	}
	if version > 4 {
		c.skip("DeepSeek Harness 有尚未支持的会话版本，未使用旧副本代替。")
		return
	}
	c.clientFile(dir, name, func(src io.Reader) {
		if strings.HasSuffix(name, ".zstd") {
			dec, err := zstd.NewReader(src, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true),
				zstd.WithDecoderMaxMemory(32<<20), zstd.WithDecoderMaxWindow(32<<20))
			if err != nil {
				c.skip(badRecord)
				return
			}
			defer dec.Close()
			src = dec
		}
		// Bound decompressed bytes per session and per physical line. Keep
		// validated rows before a corrupt frame and continue with other files.
		r := &io.LimitedReader{R: src, N: 512 << 20}
		before := c.Skipped
		c.readDSH(r, version, inDB)
		if r.N == 0 {
			c.skip("DeepSeek Harness 单份会话已达到 512 MiB 读取上限，可能不完整。")
		}
		if c.Skipped > before {
			c.warn("DeepSeek Harness 部分记录损坏或不完整，仅保留可核实的用量。")
		}
	})
}

func (c *collector) readDSH(r *io.LimitedReader, version int, inDB map[string]bool) {
	var session string
	var inherited int64
	var seeded, headerRead bool
	c.clientLines(r, func(line []byte) {
		if !headerRead {
			headerRead = true
			var h struct {
				Type       string `json:"type"`
				ID         string `json:"id"`
				Version    *int   `json:"version"`
				SeedLength int64  `json:"seedLength"`
				IsSeeded   bool   `json:"isSeeded"`
			}
			if json.Unmarshal(line, &h) != nil || h.Type != "session" || h.ID == "" || h.Version == nil || *h.Version != version || h.SeedLength < 0 {
				c.skip(badRecord)
				return
			}
			if inDB[ai.Digest("session", "dsh", h.ID)] {
				return
			}
			session, inherited, seeded = h.ID, h.SeedLength, h.IsSeeded
			return
		}
		if session == "" {
			return
		}
		// Old packed chunk payloads and extension events have unrelated
		// shapes. Decode their envelope only, never interpret them as usage.
		var header struct {
			Type string `json:"type"`
			Seq  *int64 `json:"seq"`
			Time int64  `json:"time"`
		}
		if json.Unmarshal(line, &header) != nil {
			c.skip(badRecord)
			return
		}
		if header.Type != "assistant/message" && header.Type != "compaction/summary" && header.Type != "session/end-seed" {
			return
		}
		var row struct {
			Data struct {
				Inherited bool   `json:"inherited"`
				Model     string `json:"model"`
				Message   struct {
					Source struct {
						Model string `json:"model"`
					} `json:"source"`
				} `json:"message"`
				Usage *struct {
					Input     *int64 `json:"inputTokens"`
					Output    *int64 `json:"outputTokens"`
					Read      int64  `json:"cacheReadTokens"`
					Write     int64  `json:"cacheWriteTokens"`
					Reasoning int64  `json:"reasoningTokens"`
				} `json:"usage"`
			} `json:"data"`
		}
		if json.Unmarshal(line, &row) != nil {
			c.skip(badRecord)
			return
		}
		if seeded {
			if header.Type == "session/end-seed" && row.Data.Inherited {
				seeded = false
			}
			return
		}
		if header.Type == "session/end-seed" {
			return
		}
		u := row.Data.Usage
		if u == nil {
			return
		}
		if header.Seq == nil || *header.Seq < 0 || header.Time <= 0 || u.Input == nil || u.Output == nil {
			c.skip(badRecord)
			return
		}
		if *header.Seq < inherited {
			return
		}
		e := ai.Event{Client: "dsh", At: time.UnixMilli(header.Time).UTC().Format(time.RFC3339Nano),
			Model: magpieModel(row.Data.Message.Source.Model, row.Data.Model),
			Input: *u.Input, Output: *u.Output, CacheRead: u.Read, CacheWrite: u.Write, Reasoning: u.Reasoning}
		c.emit(e, session, "", session+"\x00"+strconv.FormatInt(*header.Seq, 10))
	})
	if !headerRead || seeded {
		c.skip(badRecord)
	}
}
