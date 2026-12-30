package main

import (
	ai "ccapis.xyz/starletter/internal/annualimport"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fixtureApp(t *testing.T) *app {
	t.Helper()
	return &app{host: "127.0.0.1:52423", key: random(32), home: t.TempDir(), cancel: func() {}}
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientUploadConsent(t *testing.T) {
	a := fixtureApp(t)
	a.events = map[string][]ai.Event{"fixture": {{Input: 10, Client: "codex"}}}
	a.ticket = ai.Ticket{Token: "fixture-token", ExpiresAt: time.Now().Add(time.Minute)}
	reads := 0
	a.device = func(context.Context) string { reads++; return "" }
	ids := []string{"fixture"}
	local(t, a, "upload", map[string]any{"sessions": ids}, 400)
	local(t, a, "upload", map[string]any{"sessions": ids, "consent": true, "device": random(32)}, 400)
	if reads != 0 {
		t.Fatal("read a device ID without consent")
	}
	local(t, a, "upload", map[string]any{"sessions": ids, "consent": true}, 422)
	if reads != 1 || a.ticket.Token == "" {
		t.Fatal("missing device consumed a ticket")
	}
}

func TestClientCSV(t *testing.T) {
	a := fixtureApp(t)
	const header = "time,model,input_tokens,output_tokens\n"
	runCSV(t, a, strings.NewReader(header+"\"unfinished"), "", 422)
	p := runCSV(t, a, strings.NewReader(header+strings.Repeat("2026-08-01T00:00:00Z,gpt-5.4,99999999,1\n", 51)), "", 200)
	if len(p.Sessions) != 1 || len(p.Sessions[0].Models) != 1 {
		t.Fatal("missing models")
	}
	m := p.Sessions[0].Models[0]
	if m.Records != 2 || m.Requests != 51 || m.Input+m.Output != 5_100_000_000 {
		t.Fatal("lost counters")
	}
}

func local(t *testing.T, a *app, path string, body any, status int) string {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://"+a.host+"/local/"+path, strings.NewReader(string(data)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Local-Key", a.key)
	req.Header.Set("Origin", "http://"+a.host)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("%s got %d, expected %d: %s", path, w.Code, status, w.Body.String())
	}
	return w.Body.String()
}
func TestLocalBoundary(t *testing.T) {
	a := fixtureApp(t)
	for _, p := range []struct{ host, origin, key string }{
		{"elsewhere.invalid", "http://" + a.host, a.key},
		{a.host, "null", a.key},
		{a.host, "https://elsewhere.invalid", a.key},
		{a.host, "http://" + a.host, "bad"},
	} {
		req := httptest.NewRequest("POST", "http://"+p.host+"/local/config", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", p.origin)
		req.Header.Set("X-Local-Key", p.key)
		rec := httptest.NewRecorder()
		a.ServeHTTP(rec, req)
		if rec.Code != 403 {
			t.Fatalf("local guard %d", rec.Code)
		}
	}
	local(t, a, "scan", map[string]string{"path": "../private"}, 400)
	local(t, a, "scan", map[string]any{"clients": []string{"../../etc"}}, 422)
	if client.Timeout > 3*time.Minute || client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("unsafe HTTP configuration")
	}
}
func runCSV(t *testing.T, a *app, src io.Reader, clients string, want int) snapshot {
	t.Helper()
	req := httptest.NewRequest("POST", "http://"+a.host+"/local/scan-csv", src)
	req.Header.Set("Content-Type", "text/csv")
	req.Header.Set("X-Local-Clients", clients)
	req.Header.Set("X-Local-Key", a.key)
	req.Header.Set("Origin", "http://"+a.host)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Code != want || strings.Contains(w.Body.String(), "private-") {
		t.Fatalf("CSV HTTP %d (expected %d), response must be sanitized", w.Code, want)
	}
	var p snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}
