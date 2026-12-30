package scan

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

func csvSources(sources ...string) func() (io.Reader, error) {
	return func() (io.Reader, error) {
		if len(sources) == 0 {
			return nil, io.EOF
		}
		first := sources[0]
		sources = sources[1:]
		return strings.NewReader(first), nil
	}
}

func TestMultiCSVOverlappingExports(t *testing.T) {
	// Same requests, differently ordered columns, times and cache conventions.
	const one = `time,model,agent,input_tokens,output_tokens,cache_read_tokens,response_id,session
2026-01-01T04:58:01.120+08:00,gpt-5.4,codex,100,10,400,private-a,private-session
2026-01-01T04:58:01.120+08:00,gpt-5.4,codex,100,10,400,private-b,private-session
`
	const two = `timestamp,app,model_id,prompt_tokens,completion_tokens,cached_tokens,response_id,session_id
2025-12-31T20:58:01.12Z,Codex CLI,gpt-5.4,500,10,400,private-b,private-session
2025-12-31T21:00:00Z,Codex CLI,gpt-5.4,500,10,400,private-c,private-session
`
	for _, files := range [][]string{{one, one, "\ufeff" + two}, {two, one, one}} {
		r, err := ReadUsageCSVs(csvSources(files...), 2026, nil)
		if err != nil || len(r.Events) != 1 || r.Files != 3 || r.CSV.Files != 3 || r.CSV.Rows != 6 ||
			r.CSV.Calls != 3 || r.CSV.Repeated != 3 || r.CSV.CrossFile != 3 || r.CSV.CrossFileTokens != 1530 ||
			r.CSV.RepeatedTokens != 1530 || r.Duplicates != 3 || r.Overlap.Calls != 0 {
			t.Fatalf("unbalanced imports: %v %+v %+v", err, r, r.CSV)
		}
		e := r.Events[0]
		if e.Count != 3 || e.Total() != 1530 || e.CacheRead != 1200 || r.Night[e.ID] != (NightStats{2, "04:58"}) {
			t.Fatalf("lost call, cache, or real timestamp: %+v %+v", e, r.Night)
		}
		data, _ := json.Marshal(r)
		if strings.Contains(string(data), "private-") {
			t.Fatal("private file contents escaped the scanner")
		}
	}
}

func TestMultiCSVPreservesIndependentCalls(t *testing.T) {
	const header = "created_at,model,client,input_tokens,output_tokens,request_id\n"
	const call = "2026-07-01T00:01:10Z,kimi-k2.5,kimi,90,5,\n"
	const other = "2026-07-01T00:01:10Z,kimi-k2.5,kimi,90,5,private-other\n"
	const extra = "2026-07-01T00:01:10.001Z,kimi-k2.5,kimi,90,5,\n"
	a := header + call + call + other
	b := header + call + extra
	for _, order := range [][]string{{a, b, a}, {b, a, a}} {
		r, err := ReadUsageCSVs(csvSources(order...), 2026, nil)
		if err != nil || len(r.Events) != 1 || r.Events[0].Total() != 380 || r.Events[0].Count != 4 ||
			r.CSV.CrossFile != 4 || r.CSV.CrossFileTokens != 380 {
			t.Fatalf("calls collapsed or duplicated: %v %+v", err, r)
		}
	}
}

func TestMultiCSVAndLocalGateway(t *testing.T) {
	const header = "time,model,agent,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,source,session,response_id\n"
	const proxy = "2026-02-20T12:00:00Z,gpt-5.3-codex,codex,400,32,1500,68,6,proxy,private-s,private-r\n"
	const log = "2026-02-20T12:02:00Z,gpt-5.3-codex,codex,400,32,1500,68,6,log,private-s,\n"
	auto := Result{proofs: map[string]proof{}}
	for _, client := range []string{"codex", "magpie", "ccswitch"} {
		e := reconciliationCall(client, client)
		auto.Events = append(auto.Events, e)
		auto.proofs[e.ID] = evidence("private-s", "", "private-r")
	}
	retry := reconciliationCall("codex", "retry")
	auto.Events = append(auto.Events, retry)
	auto.proofs[retry.ID] = evidence("private-s", "", "private-other")
	r, err := ReadUsageCSVs(csvSources(header+log, header+proxy+proxy, header+proxy+log), 2026, &auto)
	if err != nil || r.CSV.Calls != 1 || r.CSV.Repeated != 3 || r.CSV.CrossFile != 2 ||
		r.CSV.LogCalls != 0 || r.Overlap.Calls != 4 || len(auto.Events) != 1 || auto.Events[0] != retry ||
		r.CSV.RepeatedTokens+r.Overlap.Tokens != 14000 || r.Events[0].Total() != 2000 {
		t.Fatalf("combined scan mismatch: %v %+v %+v %+v", err, r.CSV, r.Overlap, auto)
	}
}

func TestMultiCSVNoPartialResult(t *testing.T) {
	const good = "time,model,input_tokens,output_tokens\n2026-02-20T12:00:00Z,gpt-5.4,5000,20\n"
	many := make([]string, MaxCSVFiles+1)
	for i := range many {
		many[i] = good
	}
	var calls int
	for _, next := range []func() (io.Reader, error){
		csvSources(), csvSources(good, ""), csvSources(good, good+"\"unfinished"),
		csvSources(good, "missing,columns\n"), csvSources(many...),
		func() (io.Reader, error) {
			calls++
			if calls == 1 {
				return strings.NewReader(good), nil
			}
			return nil, errors.New("failed stream")
		},
	} {
		e := ai.Event{Client: "codex", At: "2026-02-20T12:00:00Z", Model: "gpt-5.4", Input: 5000, Output: 20}
		auto := Result{Events: []ai.Event{e}}
		r, err := ReadUsageCSVs(next, 2026, &auto)
		if err == nil || len(r.Events) != 0 || !reflect.DeepEqual(auto, Result{Events: []ai.Event{e}}) {
			t.Fatalf("invalid file published partial data: %v %+v %+v", err, r, auto)
		}
	}
}
