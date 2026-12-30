package scan

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync/atomic"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
	_ "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/util/ioutil"
	"github.com/ncruces/go-sqlite3/vfs/readervfs"
)

// Each mirror is a separate measurement. Never add a synchronized session
// table to its upstream gateway, and never turn a daily rollup into a proof.
type usageDB struct{ client, label, directory, file, query string }

var usageDBs = []usageDB{
	{"opencode", "OpenCode", ".local/share/opencode", "opencode.db", ""},
	{"cockpit", "Cockpit 网关", ".antigravity_cockpit", "codex_local_access_logs.sqlite", `SELECT request_id,timestamp,coalesce(model_id,''),input_tokens,output_tokens,coalesce(cached_tokens,0),coalesce(reasoning_tokens,0),total_tokens FROM request_logs WHERE total_tokens>0`},
	{"cockpit_session", "Cockpit 会话", ".antigravity_cockpit", "codex_session_usage.sqlite", `SELECT request_id,timestamp,coalesce(model,''),input_tokens,output_tokens,coalesce(cached_input_tokens,0),0,input_tokens+output_tokens FROM session_usage_events WHERE input_tokens+output_tokens>0`},
	{"antigravity_tools", "Antigravity Tools", ".antigravity_tools", "token_stats.db", `SELECT id,timestamp,coalesce(model,''),input_tokens,output_tokens,0,0,total_tokens FROM token_usage WHERE total_tokens>0`},
	{"ccswitch", "CC Switch 明细", ".cc-switch", "cc-switch.db", `SELECT request_id,created_at,coalesce(model,''),input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,app_type,input_token_semantics FROM proxy_request_logs WHERE input_tokens+output_tokens+cache_read_tokens+cache_creation_tokens>0`},
	{"ccswitch_daily", "CC Switch 日归档", ".cc-switch", "cc-switch.db", `SELECT date,app_type,coalesce(model,''),input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,request_count,input_token_semantics FROM usage_daily_rollups WHERE request_count>0`},
}
var readerID atomic.Uint64

func (c *collector) databases(root *os.Root, selected map[string]bool) {
	for _, spec := range usageDBs {
		if selected[spec.client] {
			c.readDatabase(root, spec)
		}
	}
}

func (c *collector) readDatabase(root *os.Root, spec usageDB) {
	dir := root
	for _, part := range strings.Split(spec.directory, "/") {
		dirInfo, err := dir.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			c.skip(unreadable)
			return
		}
		if !dirInfo.IsDir() || isLink(dirInfo) {
			c.skip(unsafePath)
			return
		}
		dir, err = dir.OpenRoot(part)
		if err != nil {
			c.skip(unreadable)
			return
		}
		defer dir.Close()
		if actual, err := dir.Stat("."); err != nil || !os.SameFile(dirInfo, actual) {
			c.skip(unsafePath)
			return
		}
	}
	info, err := dir.Lstat(spec.file)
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
	f, err := dir.Open(spec.file)
	if err != nil {
		c.skip(unreadable)
		return
	}
	defer f.Close()
	reader := ioutil.NewSizeReaderAt(f)
	withWAL := spec.client == "opencode" || spec.client == "zcode" || spec.client == "dsh"
	var wal *usageWAL
	unchanged := func() bool {
		actual, err := f.Stat()
		if err != nil || !os.SameFile(info, actual) || info.Size() != actual.Size() || !info.ModTime().Equal(actual.ModTime()) {
			return false
		}
		if current, err := dir.Lstat(spec.file); err != nil || isLink(current) || !os.SameFile(info, current) {
			return false
		}
		for _, ext := range []string{"-journal", "-wal"} {
			side, err := dir.Lstat(spec.file + ext)
			if errors.Is(err, fs.ErrNotExist) {
				if ext == "-wal" && wal != nil {
					return false
				}
				continue
			}
			if err != nil || isLink(side) || !side.Mode().IsRegular() {
				return false
			}
			if ext == "-wal" && withWAL {
				if wal != nil {
					return wal.matches(side)
				}
				if side.Size() > 0 {
					return false
				}
			} else if side.Size() > 0 {
				if ext == "-journal" {
					return false
				}
				c.warn(spec.label + " 有尚未写回主库的记录，当前仅含已写回的数据。请退出原程序后重扫。")
			}
		}
		return true
	}
	if withWAL {
		wal, err = usageSnapshot(dir, spec.file, f)
		if err != nil {
			c.skip(spec.label + " 的数据库日志不可安全读取。请正常退出原程序后重扫。")
			return
		}
		if wal != nil {
			reader = wal
		}
	}
	if !unchanged() {
		c.skip(spec.label + " 正在写入，请退出原程序后重扫。")
		return
	}
	// SQLite sees only this already-opened read-only handle. It cannot follow
	// a user-controlled DSN, attach a sibling file, or create journal files.
	name := fmt.Sprintf("usage%d.db", readerID.Add(1))
	readervfs.Create(name, reader)
	defer readervfs.Delete(name)
	db, err := sql.Open("sqlite3", "file:"+name+"?vfs=reader&mode=ro&immutable=1")
	if err != nil {
		c.skip(unreadable)
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tmp := collector{year: c.year, seen: map[string]int{}}
	c.Files++
	if err = tmp.usageRows(ctx, db, spec); err != nil || !unchanged() {
		c.skip(spec.label + " 数据库正在变化或格式不兼容，本次未计入。请退出原程序后重扫。")
		return
	}
	// Only publish each database's collected rows after its final check.
	c.Events = append(c.Events, tmp.Events...)
	if c.proofs == nil {
		c.proofs = map[string]proof{}
	}
	for id, v := range tmp.proofs {
		c.proofs[id] = v
	}
	if c.Hints == nil {
		c.Hints = map[string]ModelHint{}
	}
	for id, v := range tmp.Hints {
		v.Key = spec.client + "-" + v.Key
		c.Hints[id] = v
	}
	c.Skipped += tmp.Skipped
	c.Duplicates += tmp.Duplicates
	for _, w := range tmp.Warnings {
		c.warn(w)
	}
}
func (c *collector) usageRows(ctx context.Context, db *sql.DB, spec usageDB) error {
	for _, pragma := range []string{"PRAGMA trusted_schema=OFF", "PRAGMA temp_store=MEMORY", "PRAGMA query_only=ON"} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			return err
		}
	}
	if spec.client == "opencode" {
		return c.openCodeRows(ctx, db)
	}
	if spec.client == "zcode" || spec.client == "dsh" {
		return c.nativeAgentRows(ctx, db, spec.client)
	}
	// Only real tables are valid. A renamed table, view or virtual table is
	// never a reason to read a wider schema or select private fields.
	table := strings.Fields(strings.Split(spec.query, " FROM ")[1])[0]
	var kind string
	if err := db.QueryRowContext(ctx, `SELECT type FROM pragma_table_list WHERE schema='main' AND name=?`, table).Scan(&kind); err != nil || kind != "table" {
		return errors.New("schema")
	}
	query := spec.query
	if strings.HasPrefix(spec.client, "ccswitch") {
		var found int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info(?) WHERE name='input_token_semantics'`, table).Scan(&found); err != nil {
			return err
		}
		if found == 0 {
			query = strings.Replace(query, "input_token_semantics", "0", 1)
		}
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	archive := map[string]ai.Event{}
	for rows.Next() {
		e := ai.Event{Client: spec.client}
		var id, app, date string
		var stamp, total, sem int64
		switch spec.client {
		case "ccswitch_daily":
			err = rows.Scan(&date, &app, &e.Model, &e.Input, &e.Output, &e.CacheRead, &e.CacheWrite, &e.Count, &sem)
			day, parse := time.ParseInLocation(time.DateOnly, date, beijing)
			if err != nil || parse != nil || e.Count < 1 || e.Count > 10_000_000 || !ccInput(&e, app, sem) {
				c.skip(badRecord)
				continue
			}
			if day.Year() != c.year {
				continue
			}
			e.At = day.UTC().Format(time.RFC3339)
			key := date + "\x00" + app + "\x00" + e.Model
			old := archive[key]
			e.Count += old.Count
			e.Input += old.Input
			e.Output += old.Output
			e.CacheRead += old.CacheRead
			e.CacheWrite += old.CacheWrite
			archive[key] = e
			continue
		case "ccswitch":
			err = rows.Scan(&id, &stamp, &e.Model, &e.Input, &e.Output, &e.CacheRead, &e.CacheWrite, &app, &sem)
			if err != nil || !ccInput(&e, app, sem) {
				c.skip(badRecord)
				continue
			}
		default:
			err = rows.Scan(&id, &stamp, &e.Model, &e.Input, &e.Output, &e.CacheRead, &e.Reasoning, &total)
			if err != nil || e.Input+e.Output != total || !sane(e.Input, e.Output, e.CacheRead, e.Reasoning) {
				c.skip(badRecord)
				continue
			}
			e.Input -= e.CacheRead
		}
		t := time.Unix(stamp, 0)
		if stamp >= 100_000_000_000 {
			t = time.UnixMilli(stamp)
		}
		if stamp <= 0 || strings.TrimSpace(id) == "" {
			c.skip(badRecord)
			continue
		}
		e.At = t.UTC().Format(time.RFC3339Nano)
		day := t.In(beijing).Format(time.DateOnly)
		if spec.client == "antigravity_tools" {
			c.emit(e, day, "", fmt.Sprintf("%s/%d/%s", id, stamp, e.Model))
		} else {
			c.emit(e, day, id, "")
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for key, e := range archive {
		if e.Count > 10_000_000 {
			c.skip(badRecord)
			continue
		}
		c.emit(e, e.At, "", key)
	}
	return nil
}

// CC Switch stores both session imports and normalized proxy counters.
func ccInput(e *ai.Event, app string, sem int64) bool {
	if !sane(e.Input, e.Output, e.CacheRead, e.CacheWrite) || sem < 0 || sem > 2 {
		return false
	}
	// Same partition as CC Switch services/sql_helpers.rs. Claude's input
	// excludes both cache counters. Version zero only included reads.
	switch app {
	case "codex", "gemini", "grokbuild", "agy":
		if sem == 0 && e.Input >= e.CacheRead {
			e.Input -= e.CacheRead
		}
		if sem == 1 && e.Input >= e.CacheRead+e.CacheWrite {
			e.Input -= e.CacheRead + e.CacheWrite
		}
	}
	return e.Input >= 0 && e.Total() <= e.TokenLimit()
}
