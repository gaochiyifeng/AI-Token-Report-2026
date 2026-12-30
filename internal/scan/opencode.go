package scan

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// OpenCode 2 stores assistant messages under session_message. Older installs
// store the role in message.data. The same calls can appear in migrated rows
// and step parts, so only read message counters and identify each by its ID.
func (c *collector) openCodeRows(ctx context.Context, db *sql.DB) error {
	found := false
	for _, table := range []string{"session_message", "message"} {
		var kind string
		err := db.QueryRowContext(ctx, `SELECT type FROM pragma_table_list WHERE schema='main' AND name=?`, table).Scan(&kind)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil || kind != "table" {
			return errors.New("opencode schema")
		}
		found = true
		// Only project counters, public model candidate, timestamp and the
		// two IDs to be hashed. Never pass content or parts to the collector.
		where := `type='assistant'`
		if table == "message" {
			where = `json_extract(data,'$.role')='assistant'`
		}
		rows, err := db.QueryContext(ctx, `
			SELECT id, session_id, time_created,
			       coalesce(json_extract(data,'$.model.id'),json_extract(data,'$.modelID'),''),
			       coalesce(json_extract(data,'$.tokens.input'),0),
			       coalesce(json_extract(data,'$.tokens.output'),0),
			       coalesce(json_extract(data,'$.tokens.reasoning'),0),
			       coalesce(json_extract(data,'$.tokens.cache.read'),0),
			       coalesce(json_extract(data,'$.tokens.cache.write'),0),
			       coalesce(json_extract(data,'$.tokens.total'),0)
			FROM `+table+`
			WHERE CASE WHEN json_valid(data) THEN (`+where+`) AND json_type(data,'$.tokens')='object' ELSE 0 END`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, session string
			var stamp, total int64
			e := ai.Event{Client: "opencode"}
			err := rows.Scan(&id, &session, &stamp, &e.Model, &e.Input, &e.Output, &e.Reasoning, &e.CacheRead, &e.CacheWrite, &total)
			if err != nil || strings.TrimSpace(id) == "" || stamp <= 0 || !sane(e.Input, e.Output, e.Reasoning, e.CacheRead, e.CacheWrite, total) {
				c.skip(badRecord)
				continue
			}
			t := time.UnixMilli(stamp)
			if stamp < 100_000_000_000 {
				t = time.Unix(stamp, 0)
			}
			e.At = t.UTC().Format(time.RFC3339Nano)
			// OpenCode reports generated text and reasoning separately.
			// Some adapters include reasoning in output and declare a total.
			if total == 0 || total != e.Total() || e.Reasoning > e.Output {
				e.Output += e.Reasoning
			}
			e.Model = strings.ToLower(strings.TrimSpace(e.Model))
			e.Model = e.Model[strings.LastIndexByte(e.Model, '/')+1:]
			c.emit(e, session, "", id)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if !found {
		return errors.New("opencode schema")
	}
	return nil
}
