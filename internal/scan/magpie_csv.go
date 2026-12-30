package scan

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// Only a fixed vocabulary can leave this machine. Raw agent strings can be
// local machine names; providers may be private account names or endpoints.
func magpieAgent(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "deepseek-harness", "deepseek_harness":
		return "dsh"
	case "claude-cli", "claude-code", "claude code":
		return "claude"
	case "codex desktop", "codex_exec", "codex-tui", "codex_vscode", "codex cli", "codex-cli":
		return "codex"
	case "gemini-cli", "gemini cli":
		return "gemini"
	case "workbuddy-ai":
		return "workbuddy"
	case "grok build", "grok-build", "grok cli", "grokbuild":
		return "grok"
	case "kimi code", "kimi cli", "kimi-cli", "kimi-code":
		return "kimi"
	case "opencode go", "opencode-go", "opencode_go", "opencode zen", "opencode-zen":
		return "opencode"
	case "cline cli", "cline-cli":
		return "cline"
	case "command code", "command-code", "commandcode":
		return "command_code"
	case "jev", "typesafe / jev", "typesafe/jev":
		return "typesafe"
	case "ollama cloud", "ollama_cloud", "ollama-cloud":
		return "ollama"
	case "python-requests", "python-urllib", "go-http-client", "curl", "powershell", "node", "openai":
		return "sdk"
	}
	if ai.ValidAgent(s) && s != "" {
		return s
	}
	return "other"
}

func magpieModel(names ...string) string {
	for _, name := range names {
		n := strings.ToLower(strings.TrimSpace(name))
		n = n[strings.LastIndexByte(n, '/')+1:]
		switch n {
		case "deepseek-v4-1-flash", "auto-deepseek-v4-1-flash":
			return "deepseek-v4.1-flash"
		case "deepseek-v4.1-pro-sg", "deepseek-v41-pro", "deepseek-v4-1-pro":
			return "deepseek-v4.1-pro"
		}
		if m := ai.SafeModel(n); m != "unknown" {
			return m
		}
	}
	return "unknown"
}

type CSVStats struct {
	Files           int   `json:"files"`
	CrossFile       int   `json:"crossFile"`
	CrossFileTokens int64 `json:"crossFileTokens"`
	Repeated        int   `json:"repeated"`
	RepeatedTokens  int64 `json:"repeatedTokens"`
	Rows            int   `json:"rows"`
	Calls           int   `json:"calls"`
	Zero            int   `json:"zero"`
	Outside         int   `json:"outside"`
	Invalid         int   `json:"invalid"`
	LogCalls        int   `json:"logCalls"`
	LogTokens       int64 `json:"logTokens"`
	ReasoningFixes  int   `json:"reasoningFixes"`
	Unknown         int   `json:"unknown"`
}

type ModelHint struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Suggest string `json:"suggest,omitempty"`
}

// Alias labels are for the local preview only. Untrusted model text, URLs
// and route names must not become public model names automatically.
func (c *collector) hint(raw, requested string) ModelHint {
	if c.hintKeys == nil {
		c.hintKeys = make(map[string]ModelHint)
	}
	if c.Hints == nil {
		c.Hints = make(map[string]ModelHint)
	}
	suggest := magpieModel(requested)
	if suggest == "unknown" {
		suggest = ""
	}
	k := ai.Digest("local", "alias", raw+"\x00"+suggest)
	if v, ok := c.hintKeys[k]; ok {
		return v
	}
	label := "未公开型号"
	if strings.EqualFold(raw, "dfmodel") {
		label = "dfmodel"
	}
	if raw == "" {
		label = "未提供型号"
	}
	if len(c.hintKeys) >= 512 {
		return ModelHint{}
	}
	v := ModelHint{Key: strconv.Itoa(len(c.hintKeys) + 1), Label: label, Suggest: suggest}
	c.hintKeys[k] = v
	return v
}

// Limit both a physical line and a quoted multiline record. csv.Reader can
// read ahead a few KiB, so track its logical InputOffset between records.
type limitedRecord struct {
	r     io.Reader
	limit int64
}

func (lr *limitedRecord) Read(p []byte) (int, error) {
	if lr.limit <= 0 {
		return 0, errors.New("oversize csv record")
	}
	n, err := lr.r.Read(p[:min(int64(len(p)), lr.limit)])
	lr.limit -= int64(n)
	return n, err
}

// All files share one per-call comparison and aggregation pass. No batch is
// published and no native measurement is removed until every file is valid.
func readUsageCSVs(next func() (io.Reader, error), year int, auto *Result, multi bool) (Result, error) {
	if auto == nil {
		auto = &Result{}
	}
	stats := &CSVStats{}
	var pairs csvMirrors
	matcher := newReconciliation(auto)
	type detail struct {
		bucket int
		parts  [5]uint32
		minute uint16
		match  *observation
	}
	// Retain only counts and candidates, never CSV text. Resolve cross-log
	// mirrors against individual rows before finalizing any daily totals.
	var details []detail
	seen := make(csvOccurrences)
	c := collector{Result: Result{CSV: stats, Events: []ai.Event{}, Warnings: []string{}, Night: make(map[string]NightStats)}}
	type key struct{ day, model, agent, channel, alias string }
	hints := map[int]ModelHint{}
	active := make(map[key]int)

	remaining := int64(MaxCSVBytes)
	for {
		source, nextErr := next()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			return Result{}, nextErr
		}
		if c.Files >= MaxCSVFiles || source == nil {
			return Result{}, errors.New("每次最多选择 32 份 CSV。")
		}
		c.Files++
		stats.Files++
		initialRows := stats.Rows
		limited := &io.LimitedReader{R: source, N: remaining + 1}
		readFile := func(r io.Reader) error {
			const maxRecord = 2 << 20
			// Strip the BOM before parsing a quoted first field.
			reader := bufio.NewReader(r)
			if b, _ := reader.Peek(3); string(b) == "\ufeff" {
				_, _ = reader.Discard(3)
			}
			stream := &limitedRecord{r: reader, limit: maxRecord}
			in := csv.NewReader(stream)
			in.ReuseRecord = true
			header, err := in.Read()
			if err != nil || len(header) > 256 {
				return errors.New("CSV 表头无效。请使用 UTF-8 编码的完整请求导出。")
			}
			fields := make(map[string]int, len(header))
			names := make([]string, len(header))
			for i, v := range header {
				k := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(v, "\ufeff")))
				if _, ok := fields[k]; ok || k == "" {
					return errors.New("CSV 列名为空或重复，请重新导出。")
				}
				fields[k] = i
				names[i] = k
			}
			indexes := usageColumnIndexes(fields)
			for _, key := range []string{"time", "input_tokens", "output_tokens"} {
				if len(indexes[key]) == 0 {
					return errors.New("请提供逐次用量 CSV，需包含时间、输入和输出。支持 time、timestamp 或 created_at，以及 input_tokens/output_tokens、prompt_tokens/completion_tokens 或 prompt_eval_count/eval_count。")
				}
			}
			for _, k := range []string{"count", "request_count", "requests", "modelcalls", "model_calls"} {
				if _, ok := fields[k]; ok {
					return errors.New("请选择每行一次请求的 CSV，暂不接受已经合并请求数的报表。")
				}
			}
			if len(indexes["api key name"]) > 0 && len(indexes["billed cost"]) > 0 && len(indexes["cache creation tokens"]) > 0 {
				c.warn("这是 Sub2API 用量导出格式。若文件来自当前网站，请勿回传，避免将站内用量再次计入。")
			}
			var row []string
			cell := func(k string) (string, string) {
				for _, i := range indexes[k] {
					if v := strings.TrimSpace(row[i]); v != "" {
						return v, names[i]
					}
				}
				return "", ""
			}
			value := func(k string) string {
				v, _ := cell(k)
				return v
			}
			parseCounter := func(v string) int64 {
				if v == "" {
					return 0
				}
				n, err := strconv.ParseInt(v, 10, 64)
				if err != nil || n < 0 || n > 100_000_000 {
					return -1
				}
				return n
			}
			counter := func(k string) int64 { return parseCounter(value(k)) }
			for {
				offset := in.InputOffset()
				stream.limit = maxRecord
				row, err = in.Read()
				if err == io.EOF {
					break
				}
				if err != nil || in.InputOffset()-offset > maxRecord {
					return fmt.Errorf("CSV 第 %d 条记录不完整、过长或超出文件限制。请检查后重新选择，未使用部分结果。", stats.Rows-initialRows+1)
				}
				stats.Rows++
				t, err := usageTime(value("time"))
				if err != nil {
					stats.Invalid++
					continue
				}
				t = t.In(beijing)
				if t.Year() != year {
					stats.Outside++
					continue
				}
				prompt, inputColumn := cell("input_tokens")
				cached, readColumn := cell("cache_read_tokens")
				completion, outputColumn := cell("output_tokens")
				written, writeColumn := cell("cache_write_tokens")
				input, output, read, write := parseCounter(prompt), parseCounter(completion), parseCounter(cached), parseCounter(written)
				if written == "" {
					w5, w1 := counter("cache_write_5m_tokens"), counter("cache_write_1h_tokens")
					if w5 < 0 || w1 < 0 {
						stats.Invalid++
						continue
					}
					write = w5 + w1
				}
				if min(input, output, read, write) < 0 {
					stats.Invalid++
					continue
				}
				if sem := value("input_token_semantics"); sem != "" {
					// CC Switch exposes its normalization version alongside app_type.
					e := ai.Event{Input: input, Output: output, CacheRead: read, CacheWrite: write}
					if value("app_type") == "" || !ccInput(&e, strings.ToLower(value("app_type")), parseCounter(sem)) {
						stats.Invalid++
						continue
					}
					input = e.Input
				} else {
					if cacheIncluded(inputColumn, readColumn) {
						input -= read
					}
					// Codex reports cache writes inside the input total too.
					if writeColumn == "cache_write_input_tokens" {
						input -= write
					}
				}
				reasoning := counter("reasoning_tokens")
				if outputColumn == "candidatestokencount" || outputColumn == "candidates_token_count" {
					// Gemini's candidates exclude thoughts and tool prompts.
					thoughts, tool := counter("thoughts_token_count"), counter("tool_use_prompt_token_count")
					if min(input, thoughts, tool) < 0 {
						stats.Invalid++
						continue
					}
					input += tool
					output += thoughts
					reasoning = thoughts
				}
				total := input + output + read + write
				if declared := value("total_tokens"); input < 0 || total > 100_000_000 || (declared != "" && parseCounter(declared) != total) {
					stats.Invalid++
					continue
				}
				if total == 0 {
					stats.Zero++
					continue
				}
				if reasoning < 0 || reasoning > output {
					reasoning = 0
					stats.ReasoningFixes++
				}
				// A routing alias with an unconfirmed destination is not proof that
				// the requested model served this call. Count its tokens regardless.
				model := magpieModel(value("served_model"), value("model"))
				if value("served_model") == "" && value("model") == "" {
					model = magpieModel(value("sent_model"), value("requested_model"))
				}
				agent := magpieAgent(value("agent"))
				channel := magpieChannel(value("platform"), value("channel"), value("平台"), value("渠道"), value("provider"), value("session_provider"))
				isLog := strings.EqualFold(value("source"), "log")
				if seen.duplicate(c.Files, multi, t, agent, channel, model, input, output, read, write, reasoning, value, stats) {
					c.Duplicates++
					continue
				}
				var hint ModelHint
				if model == "unknown" {
					stats.Unknown++
					hint = c.hint(first(value("served_model"), value("model"), value("sent_model"), value("requested_model")), value("requested_model"))
				}
				if isLog {
					stats.LogCalls++
					stats.LogTokens += total
				}
				stats.Calls++
				k := key{t.Format(time.DateOnly), model, agent, channel, hint.Key}
				i, ok := active[k]
				if !ok || c.Events[i].Total()+total > c.Events[i].TokenLimit() || c.Events[i].Count >= 10_000_000 {
					if len(c.Events) >= 250000 {
						return errors.New("CSV 的日期、软件和型号组合超过 25 万组，请拆分检查后再选。")
					}
					i = len(c.Events)
					// The CSV reader stores a whole row in one string. A public
					// label must not keep the rest of that row alive.
					k.model, k.agent, k.channel = strings.Clone(model), strings.Clone(agent), strings.Clone(channel)
					active[k] = i
					if hint.Key != "" {
						hints[i] = hint
					}
					at := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, beijing).UTC().Format(time.RFC3339)
					c.Events = append(c.Events, ai.Event{Client: "magpie_daily", Model: k.model, Agent: k.agent, Channel: k.channel, At: at})
				}
				e := &c.Events[i]
				e.Input += input
				e.Output += output
				e.CacheRead += read
				e.CacheWrite += write
				e.Reasoning += reasoning
				e.Count++
				item := detail{bucket: i, minute: uint16(t.Hour()*60 + t.Minute()), parts: [5]uint32{uint32(input), uint32(output), uint32(read), uint32(write), uint32(reasoning)}}
				single := ai.Event{Input: input, Output: output, CacheRead: read, CacheWrite: write, Reasoning: reasoning}
				pairs.observe(len(details), t, agent, model, value("session"), value("response_id"), isLog, single)
				if len(matcher.keys[counters(single)]) != 0 {
					// Magpie's request_id can be shared across independent calls.
					p := evidence(value("session"), "", value("response_id"))
					p.duration = counter("duration_ms")
					p.requested = strings.Clone(magpieModel(value("requested_model")))
					item.match = &observation{"magpie_daily", strings.Clone(agent), strings.Clone(model), reasoning, t.UnixMilli(), p}
				}
				details = append(details, item)
				if len(details) > 2_000_000 {
					return errors.New("所选 CSV 合计超过 200 万次调用，请先按年份筛选。")
				}
			}
			return nil
		}
		err := readFile(limited)
		remaining = limited.N - 1
		if remaining < 0 {
			return Result{}, errors.New("所选 CSV 合计不能超过 1 GiB。")
		}
		if err != nil {
			if multi {
				return Result{}, fmt.Errorf("第 %d 份文件解析失败。%w", c.Files, err)
			}
			return Result{}, err
		}
	}
	if stats.Calls == 0 {
		return Result{}, fmt.Errorf("CSV 中没有可用的 %d 年记录。共 %d 行，零用量 %d 行，格式或计数异常 %d 行，跨年 %d 行。", year, stats.Rows, stats.Zero, stats.Invalid, stats.Outside)
	}
	duplicates := pairs.duplicates()
	night := map[int]NightStats{}
	for j, item := range details {
		if !duplicates[j] && item.minute < 5*60 {
			n := night[item.bucket]
			n.Requests++
			late := fmt.Sprintf("%02d:%02d", item.minute/60, item.minute%60)
			n.Late = max(n.Late, late)
			night[item.bucket] = n
		}
		if !duplicates[j] && item.match == nil {
			continue
		}
		v := item.parts
		key := usageKey{int64(v[0]), int64(v[1]), int64(v[2]), int64(v[3])}
		if duplicates[j] {
			e := &c.Events[item.bucket]
			e.Input -= key.input
			e.Output -= key.output
			e.CacheRead -= key.read
			e.CacheWrite -= key.write
			e.Reasoning -= int64(v[4])
			e.Count--
			n := key.input + key.output + key.read + key.write
			matcher.overlap.add("magpie_log", n)
			stats.Calls--
			stats.LogCalls--
			stats.LogTokens -= n
		} else {
			matcher.match(*item.match, key, nil)
		}
	}
	matcher.finish(auto)
	c.Overlap = auto.Overlap
	c.reconciled = true
	retained := c.Events[:0]
	for i := range c.Events {
		e := &c.Events[i]
		if e.Count == 0 {
			continue
		}
		e.ID = ai.Digest("event", e.Client, fmt.Sprintf("%s|%s|%s|%s|%d|%d|%d|%d|%d|%d|%d", e.At, e.Model, e.Agent, e.Channel, e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning, e.Count, i))
		if hint, ok := hints[i]; ok {
			c.Hints[e.ID] = hint
		}
		if n, ok := night[i]; ok {
			c.Night[e.ID] = n
		}
		retained = append(retained, *e)
	}
	c.Events = retained
	sort.Slice(c.Events, func(i, j int) bool {
		return c.Events[i].At < c.Events[j].At || c.Events[i].At == c.Events[j].At && c.Events[i].ID < c.Events[j].ID
	})
	c.Skipped = stats.Invalid
	if stats.Invalid > 0 {
		c.warn(fmt.Sprintf("CSV 中 %d 行的计数或时间异常，未计入，请先检查导出文件。", stats.Invalid))
	}
	if stats.Unknown > 0 {
		c.warn(fmt.Sprintf("有 %d 次调用无法确定公开型号，用量已保留。", stats.Unknown))
	}
	if stats.ReasoningFixes > 0 {
		c.warn(fmt.Sprintf("有 %d 行推理明细异常，保留了普通输入、缓存和输出。", stats.ReasoningFixes))
	}
	return c.Result, nil
}
