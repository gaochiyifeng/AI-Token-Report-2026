// Package scan extracts usage counters from local client transcripts. It does
// not export the transcripts, paths, raw identifiers, or JSON error messages.
package scan

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

type Result struct {
	Overlap    Overlap `json:"overlap"`
	proofs     map[string]proof
	reconciled bool
	Night      map[string]NightStats `json:"-"`
	Hints      map[string]ModelHint  `json:"-"`
	CSV        *CSVStats             `json:"csv,omitempty"`
	Events     []ai.Event            `json:"events"`
	Files      int                   `json:"files"`
	Skipped    int                   `json:"skipped"`
	Duplicates int                   `json:"duplicates"`
	Warnings   []string              `json:"warnings"`
}

type collector struct {
	Result
	hintKeys map[string]ModelHint
	year     int
	seen     map[string]int
}

var beijing = time.FixedZone("UTC+8", 8*3600)

// Run only considers the selected clients under an absolute local home.
// Process whole transcripts before filtering by year so that a December
// snapshot can be the baseline for January's first usage delta.
func Run(home string, year int, clients []string) (Result, error) {
	c := collector{
		Result: Result{Events: []ai.Event{}, Warnings: []string{}},
		year:   year, seen: make(map[string]int),
	}
	if year < 1 || year > 9999 || len(clients) == 0 {
		return c.Result, errors.New("请选择客户端和有效年份")
	}
	selected := map[string]bool{}
	for _, client := range clients {
		if !ai.ValidClient(client) {
			return c.Result, errors.New("不支持的客户端")
		}
		selected[client] = true
	}
	if !filepath.IsAbs(home) || strings.HasPrefix(home, `\\`) || strings.HasPrefix(home, "//") || !localVolume(home) {
		return c.Result, errors.New("请选择本机用户目录的绝对路径")
	}
	home = filepath.Clean(home)
	// Do not follow a link or junction in the home path before establishing
	// the os.Root boundary. Check ancestors from the volume root down.
	base := filepath.VolumeName(home) + string(os.PathSeparator)
	for _, part := range strings.Split(strings.TrimPrefix(home, base), string(os.PathSeparator)) {
		base = filepath.Join(base, part)
		info, err := os.Lstat(base)
		if err != nil || !info.IsDir() || isLink(info) {
			return c.Result, errors.New("本机用户目录不可用或包含链接")
		}
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return c.Result, errors.New("无法打开本机用户目录")
	}
	defer root.Close()
	if selected["codex"] {
		c.start(root, "codex", ".codex", "sessions")
		c.start(root, "codex", ".codex", "archived_sessions")
	}
	if selected["claude"] {
		c.start(root, "claude", ".claude", "projects")
	}
	if selected["gemini"] {
		c.geminiCLI(root)
	}
	if selected["antigravity"] {
		c.antigravity(root)
	}
	if selected["magpie"] {
		c.magpie(root)
	}
	c.nativeAgents(root, selected)
	c.databases(root, selected)
	if c.Files == 0 {
		c.warn("所选来源没有可读取的本地用量文件。")
	}
	sort.Slice(c.Events, func(i, j int) bool {
		a, b := c.Events[i], c.Events[j]
		if a.At == b.At {
			return a.ID < b.ID
		}
		// At has already been canonicalized to UTC. Strip the final Z so
		// that 12:00:00 sorts before 12:00:00.001 in the same second.
		return strings.TrimSuffix(a.At, "Z") < strings.TrimSuffix(b.At, "Z")
	})
	return c.Result, nil
}

func (c *collector) warn(message string) {
	for _, known := range c.Warnings {
		if message == known {
			return
		}
	}
	c.Warnings = append(c.Warnings, message)
}

func (c *collector) skip(message string) {
	c.Skipped++
	c.warn(message)
}

const (
	unreadable = "有文件或目录无法读取，统计可能不完整。"
	unsafePath = "已跳过链接、特殊文件或过深的目录。"
	badRecord  = "已跳过格式异常、时间无效或计数不合理的记录。"
)

func (c *collector) start(root *os.Root, client string, parts ...string) {
	for _, part := range parts {
		info, err := root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			c.skip(unreadable)
			return
		}
		if !info.IsDir() || isLink(info) {
			c.skip(unsafePath)
			return
		}
		root, err = root.OpenRoot(part)
		if err != nil {
			c.skip(unreadable)
			return
		}
		defer root.Close()
	}
	c.walk(root, client, 0)
}

func (c *collector) walk(root *os.Root, client string, depth int) {
	if depth > 64 {
		c.skip(unsafePath)
		return
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		c.skip(unreadable)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.Type().IsRegular() && !strings.EqualFold(filepath.Ext(name), ".jsonl") {
			continue
		}
		info, err := root.Lstat(name)
		if err != nil {
			c.skip(unreadable)
			continue
		}
		switch {
		case isLink(info):
			c.skip(unsafePath)
		case info.IsDir():
			child, err := root.OpenRoot(name)
			if err != nil {
				c.skip(unreadable)
				continue
			}
			c.walk(child, client, depth+1)
			child.Close()
		case info.Mode().IsRegular():
			f, err := root.Open(name)
			if err != nil {
				c.skip(unreadable)
				continue
			}
			c.Files++
			c.read(f, client, fileSession(name))
			f.Close()
		default:
			c.skip(unsafePath)
		}
	}
}

var sessionSuffix = regexp.MustCompile(`(?i)([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\.jsonl$`)

func fileSession(name string) string {
	if fields := sessionSuffix.FindStringSubmatch(name); fields != nil {
		return fields[1]
	}
	return ""
}

// ReadSlice lets us discard oversized lines and resume at the next newline.
// A bufio.Scanner would stop the entire file at the first oversized tool result.
const maxLine = 16 << 20

func (c *collector) read(r io.Reader, client, session string) {
	b := bufio.NewReaderSize(r, 64<<10)
	state := codexState{session: session}
	var prefix []byte
	tooLarge := false
	for {
		chunk, err := b.ReadSlice('\n')
		if len(prefix)+len(chunk) > maxLine {
			tooLarge = true
		}
		if err == bufio.ErrBufferFull {
			if !tooLarge {
				prefix = append(prefix, chunk...)
			}
			continue
		}
		if err != nil && err != io.EOF {
			c.skip(unreadable)
			return
		}
		if tooLarge {
			state.gap = true
			c.skip("已跳过超过 16 MiB 的单行记录，仍继续读取后续用量。")
		} else {
			if len(prefix) != 0 {
				chunk = append(prefix, chunk...)
			}
			line := bytes.TrimSpace(bytes.TrimPrefix(chunk, []byte("\xef\xbb\xbf")))
			if len(line) != 0 {
				if client == "codex" {
					state.line(c, line)
				} else {
					c.claude(line, session)
				}
			}
		}
		if err == io.EOF {
			return
		}
		prefix, tooLarge = nil, false
	}
}
