package scan

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
)

const openCodeDir = ".local/share/opencode"

func TestOpenCodeBothSchemas(t *testing.T) {
	home := homeDir(t)
	makeLocalDB(t, home, openCodeDir, "opencode.db", `
		CREATE TABLE session_message(id,session_id,type,time_created,data);
		INSERT INTO session_message VALUES
		('private-a','private-s','assistant',1794830083795,'{"model":{"id":"channel/DeepSeek-V4.1-Flash"},"tokens":{"input":3720,"output":22,"reasoning":25,"cache":{"read":3840,"write":0}},"content":"private-body"}'),
		('private-b','private-s','user',1794830083795,'{"tokens":{"input":9999}}'),
		('private-c','private-s','assistant',1794830083795,'{"tokens":{"input":-1,"output":40}}'),
		('private-d','private-s','assistant',1794830083795,'invalid'),
		('private-e','private-s','assistant',1704067200000,'{"tokens":{"input":9999}}');
		CREATE TABLE message(id,session_id,time_created,data);
		INSERT INTO message VALUES
		('private-a','private-s',1794830083795,'{"role":"assistant","modelID":"deepseek-v4.1-flash","tokens":{"input":3720,"output":22,"reasoning":25,"cache":{"read":3840}}}'),
		('private-f','private-s',1794830084,'{"role":"assistant","modelID":"gpt-5","tokens":{"input":3,"output":10,"reasoning":2,"cache":{"read":1,"write":4},"total":18}}'),
		('private-g','private-s',1794830085,'{"role":"assistant","modelID":"private-deployment","tokens":{"input":3,"output":10,"reasoning":2,"cache":{"read":1,"write":4},"total":20}}'),
		('private-h','private-s',1794830085,'{"role":"user","tokens":{"input":11111}}');
		CREATE TABLE session_part(message_id, data);
		INSERT INTO session_part VALUES ('private-a','{"tokens":{"input":9999}}');`)
	r := run(t, home, "opencode")
	if len(r.Events) != 3 || r.Skipped != 1 || r.Duplicates != 1 || r.Files != 1 {
		t.Fatalf("counters %+v", r)
	}
	a, b, d := r.Events[0], r.Events[1], r.Events[2]
	if a.Model != "deepseek-v4.1-flash" || a.Total() != 7607 || a.Output != 47 || a.Reasoning != 25 || a.Session == "" ||
		b.Total() != 18 || b.Model != "gpt-5" || d.Total() != 20 || d.Model != "unknown" {
		t.Fatalf("counts or model %+v", r.Events)
	}
	if raw, _ := json.Marshal(r); bytes.Contains(raw, []byte("private-")) {
		t.Fatal("private field included")
	}
}

func TestOpenCodeLegacyAndUnsafePaths(t *testing.T) {
	home := homeDir(t)
	path := makeLocalDB(t, home, openCodeDir, "opencode.db", `
		CREATE TABLE message(id,session_id,time_created,data);
		INSERT INTO message VALUES ('a','s',1794830083795,'{"role":"assistant","modelID":"gpt-5","tokens":{"input":10}}');`)
	if r := run(t, home, "opencode"); len(r.Events) != 1 || r.Events[0].Total() != 10 {
		t.Fatalf("legacy %+v", r)
	}
	if err := os.WriteFile(path+"-wal", []byte("not a wal"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := run(t, home, "opencode"); len(r.Events) != 0 || r.Skipped == 0 {
		t.Fatalf("unsafe WAL %+v", r)
	}
	other := homeDir(t)
	makeLocalDB(t, other, openCodeDir, "opencode.db", `CREATE VIEW session_message AS SELECT 'x' AS id;`)
	if r := run(t, other, "opencode"); len(r.Events) != 0 || r.Skipped == 0 {
		t.Fatalf("view accepted %+v", r)
	}
}

func TestOpenCodeCommittedWAL(t *testing.T) {
	home := homeDir(t)
	path := makeLocalDB(t, home, openCodeDir, "opencode.db", `CREATE TABLE session_message(id,session_id,type,time_created,data);`)
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;
		INSERT INTO session_message VALUES ('a','s','assistant',1794830083795,'{"model":{"id":"gpt-5"},"tokens":{"input":42}}');
		INSERT INTO session_message VALUES ('b','s','assistant',1794830083796,'{"model":{"id":"gpt-5"},"tokens":{"input":43}}');`); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path + "-wal")
	if err != nil || len(before) < 32 {
		t.Fatalf("missing WAL %v", err)
	}
	r := run(t, home, "opencode")
	if len(r.Events) != 2 || r.Events[0].Total() != 42 || r.Events[1].Total() != 43 || r.Skipped != 0 || len(r.Warnings) != 0 {
		t.Fatalf("committed WAL %+v", r)
	}
	after, err := os.ReadFile(path + "-wal")
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("WAL changed %v", err)
	}
	base, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	copyHome := homeDir(t)
	fixture(t, copyHome, openCodeDir+"/opencode.db", string(base))
	// A partial final frame does not commit the second insert.
	fixture(t, copyHome, openCodeDir+"/opencode.db-wal", string(after[:len(after)-1]))
	if r := run(t, copyHome, "opencode"); len(r.Events) != 1 || r.Events[0].Total() != 42 {
		t.Fatalf("partial commit %+v", r)
	}
	after[len(after)-1] ^= 1
	fixture(t, copyHome, openCodeDir+"/opencode.db-wal", string(after))
	if r := run(t, copyHome, "opencode"); len(r.Events) != 0 || r.Skipped == 0 {
		t.Fatalf("corrupt WAL %+v", r)
	}
}
