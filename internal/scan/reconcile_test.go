package scan

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

func reconciliationTotals(events []ai.Event) (b ai.Bucket) {
	for _, e := range events {
		b.Requests += e.Requests()
		b.Tokens += e.Total()
	}
	return b
}

// Count calls, not serialized rows, since one daily archive can carry many.
func checkReconciliation(t *testing.T, before ai.Bucket, after []ai.Event, o Overlap) {
	t.Helper()
	left := reconciliationTotals(after)
	var removed ai.Bucket
	for _, v := range o.BySource {
		removed.Tokens += v.Tokens
		removed.Requests += v.Requests
	}
	if removed.Tokens != o.Tokens || removed.Requests != int64(o.Calls) ||
		left.Requests+removed.Requests != before.Requests || left.Tokens+removed.Tokens != before.Tokens {
		t.Fatalf("unbalanced reconciliation: before %+v retained %+v removed %+v", before, left, o)
	}
}

func reconciliationCall(client, id string) ai.Event {
	return ai.Event{
		Client: client, ID: ai.Digest("event", client, id), Model: "gpt-5.3-codex", At: at,
		Input: 400, Output: 32, CacheRead: 1500, CacheWrite: 68, Reasoning: 6,
	}
}

func TestReconcileCodexAndMagpieLedger(t *testing.T) {
	home := homeDir(t)
	u := counts(1900, 32, 1500, 6)
	fixture(t, home, ".codex/sessions/example.jsonl", meta, turn, codex(at, u, u, "secret-req"))
	fixture(t, home, magpieLedger,
		`{"t":"2026-02-20T19:57:30+08:00","agent":"codex","provider":"workbuddy-ai","served":"gpt-5.3-codex","native_session":"secret-session","response_id":"secret-r","in":400,"out":32,"cache_read":1500,"reasoning":6,"status":200}`)
	r := run(t, home, "codex", "magpie")
	before := reconciliationTotals(r.Events)
	if before != (ai.Bucket{Tokens: 3864, Requests: 2}) {
		t.Fatal("expected two measurements of the same call")
	}
	assertPrivateUsage(t, r)
	r.Reconcile()
	checkReconciliation(t, before, r.Events, r.Overlap)
	if len(r.Events) != 1 || r.Events[0].Client != "magpie" || r.Events[0].Agent != "codex" ||
		r.Events[0].Channel != "workbuddy" || r.Events[0].Reasoning != 6 ||
		r.Overlap.BySource["codex"] != (ai.Bucket{Requests: 1, Tokens: 1932}) {
		t.Fatalf("lost the served model, channel or original counters: %+v", r)
	}
	assertPrivateUsage(t, r)
}

func TestReconcileConflictingResponsesSurviveRetry(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, ".claude/projects/example.jsonl", claude(at, "secret-req", "secret-response-a", 23))
	fixture(t, home, magpieLedger,
		`{"t":"2026-02-20T12:00:00Z","agent":"claude","model":"claude-opus-4-6","session":"secret-session","response_id":"secret-response-b","in":15,"out":23,"cache_read":55,"cache_write":21}`)
	r := run(t, home, "claude", "magpie")
	before := append([]ai.Event(nil), r.Events...)
	if len(before) != 2 {
		t.Fatal("missing synthetic response")
	}
	for i := 1; i <= 2; i++ {
		r.Reconcile()
		if !reflect.DeepEqual(r.Events, before) || r.Overlap.Calls != 0 {
			t.Fatalf("pass %d merged conflicting upstream responses: %+v", i, r.Overlap)
		}
		checkReconciliation(t, reconciliationTotals(before), r.Events, r.Overlap)
	}
}

func TestReconcileOneMatchPerClient(t *testing.T) {
	g := reconciliationCall("magpie", "gateway")
	g.Agent = "codex"
	a := reconciliationCall("codex", "a")
	b := reconciliationCall("codex", "b")
	for _, strong := range []bool{true, false} {
		for _, order := range [][]ai.Event{{a, b, g}, {g, b, a}, {a, g, b}} {
			r := Result{Events: append([]ai.Event(nil), order...), proofs: map[string]proof{}}
			if strong {
				r.proofs[g.ID] = evidence("secret-session", "secret-req", "")
				r.proofs[a.ID] = evidence("secret-session", "secret-req", "")
			}
			r.Reconcile()
			checkReconciliation(t, reconciliationTotals(order), r.Events, r.Overlap)
			if !strong {
				if len(r.Events) != 3 || r.Overlap.Calls != 0 || r.Overlap.Uncertain == 0 {
					t.Fatal("two indistinguishable native calls must both survive a weak match")
				}
				continue
			}
			if len(r.Events) != 2 || r.Overlap.Calls != 1 || r.Overlap.Tokens != 2000 {
				t.Fatalf("expected exactly one strongly matched record, got %+v", r.Overlap)
			}
			for _, retained := range r.Events {
				if retained.ID != g.ID && retained.ID != b.ID {
					t.Fatal("expected the unmatched native request and gateway copy")
				}
			}
		}
	}
}

func TestReconcileTwoGatewaysOneLocalRecord(t *testing.T) {
	g1, g2 := reconciliationCall("magpie", "g1"), reconciliationCall("magpie", "g2")
	g1.Agent, g2.Agent = "codex", "codex"
	n := reconciliationCall("codex", "local")
	for _, order := range [][]ai.Event{{g1, g2, n}, {g2, n, g1}, {n, g1, g2}} {
		r := Result{Events: append([]ai.Event(nil), order...)}
		r.Reconcile()
		checkReconciliation(t, reconciliationTotals(order), r.Events, r.Overlap)
		if !reflect.DeepEqual(r.Events, order) || r.Overlap.Calls != 0 || r.Overlap.Uncertain == 0 {
			t.Fatal("two indistinguishable gateway calls cannot claim one native measurement")
		}
	}
}

func TestReconcileCSVGatewayStartAndNativeCompletion(t *testing.T) {
	// Magpie reports when a stream started and Codex records usage on
	// completion. Without the duration these times are too far apart.
	const csvData = `time,duration_ms,session,agent,model,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens
2026-02-20T11:57:00Z,%s,secret-proxy,codex,gpt-5.3-codex,400,32,1500,68,6
`
	for _, duration := range []string{"180000", ""} {
		n := reconciliationCall("codex", "local")
		auto := Result{Events: []ai.Event{n}, proofs: map[string]proof{n.ID: evidence("secret-local", "", "")}}
		csv, err := ReadUsageCSV(strings.NewReader(fmt.Sprintf(csvData, duration)), 2026, &auto)
		if err != nil {
			t.Fatal(err)
		}
		checkReconciliation(t, ai.Bucket{Requests: 2, Tokens: 4000}, append(auto.Events, csv.Events...), csv.Overlap)
		if len(csv.Events) != 1 || csv.Events[0].Count != 1 || csv.Events[0].Total() != 2000 {
			t.Fatal("expected the original gateway measurement to survive")
		}
		if duration == "" {
			if len(auto.Events) != 1 || auto.Events[0].ID != n.ID || csv.Overlap.Calls != 0 {
				t.Fatal("unconfirmed completion must not suppress an earlier or later call")
			}
		} else if len(auto.Events) != 0 || csv.Overlap.BySource["codex"] != (ai.Bucket{Requests: 1, Tokens: 2000}) {
			t.Fatal("expected a match at the end of the three-minute stream")
		}
		assertPrivateUsage(t, csv)
		assertPrivateUsage(t, auto)
	}
}

func TestReconcileIndependentIdenticalCalls(t *testing.T) {
	// The same context was sent twice, each request observed in two clients.
	g1, g2 := reconciliationCall("magpie", "g1"), reconciliationCall("magpie", "g2")
	g1.Agent, g2.Agent = "codex", "codex"
	a, b := reconciliationCall("codex", "a"), reconciliationCall("codex", "b")
	r := Result{Events: []ai.Event{a, g2, b, g1}, proofs: map[string]proof{
		g1.ID: evidence("", "secret-1", ""), a.ID: evidence("", "secret-1", ""),
		g2.ID: evidence("", "secret-2", ""), b.ID: evidence("", "secret-2", ""),
	}}
	before := reconciliationTotals(r.Events)
	r.Reconcile()
	checkReconciliation(t, before, r.Events, r.Overlap)
	if !reflect.DeepEqual(r.Events, []ai.Event{g2, g1}) ||
		r.Overlap.BySource["codex"] != (ai.Bucket{Requests: 2, Tokens: 4000}) {
		t.Fatalf("independent calls were not preserved: %+v", r)
	}
}

func TestReconcileRejectsInsufficientEvidence(t *testing.T) {
	for _, variant := range []string{
		"different-input-split", "different-output", "different-reasoning", "far-away", "invalid-time",
		"other-agent", "native-only", "different-model", "shared-session-different-model",
		"same-client", "unknown-model", "small-request",
	} {
		t.Run(variant, func(t *testing.T) {
			g := reconciliationCall("magpie", "g")
			g.Agent = "codex"
			n := reconciliationCall("codex", "n")
			var shared proof
			switch variant {
			case "different-input-split":
				n.Input++
				n.CacheRead--
				shared = evidence("", "secret-request", "")
			case "different-output":
				n.Output++
				n.CacheWrite--
				shared = evidence("", "", "secret-response")
			case "different-reasoning":
				n.Reasoning++
			case "far-away":
				n.At = "2026-02-20T12:15:00.001Z"
				shared = evidence("secret-session", "", "secret-response")
			case "invalid-time":
				n.At = "bad"
			case "other-agent":
				g.Agent = "workbuddy"
			case "native-only":
				g.Client = "pi"
			case "different-model":
				n.Model = "glm-5.3"
			case "shared-session-different-model":
				shared = evidence("secret-session", "", "")
				n.Model = "deepseek-v4.1-pro"
			case "same-client":
				g.Client = n.Client
			case "unknown-model":
				g.Model, n.Model = "unknown", "unknown"
			case "small-request":
				g.Input, n.Input = 12, 12
				g.CacheRead, n.CacheRead, g.CacheWrite, n.CacheWrite = 0, 0, 0, 0
			}
			r := Result{Events: []ai.Event{g, n}, proofs: map[string]proof{g.ID: shared, n.ID: shared}}
			before := reconciliationTotals(r.Events)
			r.Reconcile()
			checkReconciliation(t, before, r.Events, r.Overlap)
			if len(r.Events) != 2 || r.Overlap.Calls != 0 {
				t.Fatal("merged independent measurements")
			}
		})
	}
}

func TestReconcilePreservesArchivesAndBalancesMultipleProxies(t *testing.T) {
	g := reconciliationCall("magpie", "proxy")
	g.Agent = "codex"
	archive := reconciliationCall("ccswitch_daily", "archive")
	archive.Count = 125
	single := reconciliationCall("magpie_daily", "daily")
	single.Count = 1
	r := Result{Events: []ai.Event{
		archive, reconciliationCall("cockpit", "other-proxy"), reconciliationCall("codex", "local"),
		single, reconciliationCall("ccswitch", "switch"), g,
	}}
	before := reconciliationTotals(r.Events)
	r.Reconcile()
	checkReconciliation(t, before, r.Events, r.Overlap)
	if !reflect.DeepEqual(r.Events, []ai.Event{archive, single, g}) || r.Overlap.Calls != 3 ||
		reconciliationTotals(r.Events) != (ai.Bucket{Requests: 127, Tokens: 6000}) {
		t.Fatalf("an aggregate or individual gateway observation was lost: %+v", r)
	}
}

func TestReconcileAmbiguousLargeBucket(t *testing.T) {
	r := Result{Events: []ai.Event{reconciliationCall("magpie", "proxy")}}
	for i := 0; i < 512; i++ {
		r.Events = append(r.Events, reconciliationCall("codex", fmt.Sprint(i)))
	}
	before := reconciliationTotals(r.Events)
	r.Reconcile()
	checkReconciliation(t, before, r.Events, r.Overlap)
	if r.Overlap.Calls != 0 || r.Overlap.Uncertain == 0 || len(r.Events) != 513 {
		t.Fatal("unbounded ambiguous matching must not suppress any calls")
	}
}

func TestReconcileCSVMirrorsAndLocalUsageTogether(t *testing.T) {
	// The second gateway request is independent. Its matching CSV log copy
	// should be removed without consuming the first native candidate twice.
	const csvData = `time,source,session,response_id,agent,model,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens
2026-02-20T12:00:00Z,,secret-session,secret-one,codex,gpt-5.3-codex,400,32,1500,68,6
2026-02-20T12:04:00Z,,secret-session,secret-two,codex,gpt-5.3-codex,401,32,1500,68,6
2026-02-20T12:07:00Z,log,secret-session,,codex,gpt-5.3-codex,401,32,1500,68,6
`
	a := reconciliationCall("codex", "one")
	b := reconciliationCall("codex", "other")
	b.Input += 20
	auto := Result{Events: []ai.Event{a, b}, proofs: map[string]proof{a.ID: evidence("secret-session", "", "")}}
	csv, err := ReadUsageCSV(strings.NewReader(csvData), 2026, &auto)
	if err != nil {
		t.Fatal(err)
	}
	if len(csv.Events) != 1 || csv.Events[0].Count != 2 || csv.Events[0].Total() != 4001 ||
		len(auto.Events) != 1 || auto.Events[0].ID != b.ID ||
		csv.Overlap.BySource["codex"] != (ai.Bucket{Requests: 1, Tokens: 2000}) ||
		csv.Overlap.BySource["magpie_log"] != (ai.Bucket{Requests: 1, Tokens: 2001}) {
		t.Fatalf("incorrect CSV/local pairing: %+v, %+v", auto.Overlap, csv.Overlap)
	}
	checkReconciliation(t, ai.Bucket{Requests: 5, Tokens: 10022}, append(auto.Events, csv.Events...), csv.Overlap)
	assertPrivateUsage(t, csv)
	assertPrivateUsage(t, auto)
}

func TestReconcileCodexTwoResponsesAndOneMirror(t *testing.T) {
	home := homeDir(t)
	u := counts(1900, 32, 1500, 6)
	msg := func(id string) string {
		return strings.Replace(codex(at, "null", u, ""), `"info":{`, `"info":{"response_id":"`+id+`",`, 1)
	}
	fixture(t, home, ".codex/sessions/ids.jsonl", meta, turn, msg("secret-1"), msg("secret-2"))
	fixture(t, home, magpieLedger, `{"t":"2026-02-20T12:00:00Z","agent":"codex","model":"gpt-5.3-codex","response_id":"secret-1","in":400,"out":32,"cache_read":1500,"reasoning":6}`)
	r := run(t, home, "codex", "magpie")
	if len(r.Events) != 3 {
		t.Fatal("two genuine calls with identical usage were collapsed")
	}
	r.Reconcile()
	checkReconciliation(t, ai.Bucket{Requests: 3, Tokens: 5796}, r.Events, r.Overlap)
	if len(r.Events) != 2 || r.Overlap.Calls != 1 || r.Overlap.Tokens != 1932 {
		t.Fatal("failed to pair exactly one response")
	}
	assertPrivateUsage(t, r)
}

func TestReconcileCCSwitchSessionUsesMessageID(t *testing.T) {
	for _, match := range []bool{true, false} {
		c := collector{year: 2026, seen: map[string]int{}}
		n := reconciliationCall("claude", "test")
		c.emit(n, "secret-session", "secret-native", "msg_secret-1")
		msg := "msg_secret-1"
		if !match {
			msg = "msg_secret-2"
		}
		c.emit(reconciliationCall("ccswitch", "proxy"), "2026-02-20", "session:"+msg, "")
		c.Reconcile()
		if (c.Overlap.Calls == 1) != match {
			t.Fatal("CC Switch local ID and upstream response were confused")
		}
		assertPrivateUsage(t, c.Result)
	}
}
