package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func multiRequest(t *testing.T, a *app, field string, inputs ...string) *http.Request {
	t.Helper()
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	for _, input := range inputs {
		part, err := writer.CreateFormFile(field, "private-filename.csv")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(input)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "http://"+a.host+"/local/scan-files", &b)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("Origin", "http://"+a.host)
	r.Header.Set("X-Local-Key", a.key)
	return r
}

func TestMultiCSVHandler(t *testing.T) {
	a := &app{host: "127.0.0.1:12345", key: random(32), home: t.TempDir()}
	const one = "time,model,input_tokens,output_tokens,agent,response_id\n2026-08-01T01:00:00Z,gpt-5.4,1000,10,codex,private-a\n"
	const two = "created_at,model_id,prompt_tokens,completion_tokens,app,response_id\n2026-08-01T09:00:00+08:00,gpt-5.4,1000,10,codex,private-a\n2026-08-01T09:00:00+08:00,gpt-5.4,1000,10,codex,private-b\n"
	dir := filepath.Join(a.home, ".config", "magpie")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "usage.jsonl"), []byte(`{"t":"2026-08-01T01:00:00Z","agent":"codex","model":"gpt-5.4","response_id":"private-a","in":1000,"out":10}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, sources := range []string{"", "magpie,codex,ccswitch"} {
		req := multiRequest(t, a, "files", one, one, two)
		req.Header.Set("X-Local-Clients", sources)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		var p snapshot
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil || p.CSV == nil || p.CSV.Files != 3 || p.CSV.Calls != 2 || p.CSV.CrossFile != 2 || p.CSV.RepeatedTokens != 2020 ||
			len(p.Sessions) != 1 || p.Sessions[0].Models[0].Requests != 2 || strings.Contains(w.Body.String(), "private-") {
			t.Fatalf("multipart status %d, bad results %+v", w.Code, p)
		}
		if (sources != "" && p.Overlap.Calls != 1) || (sources == "" && p.Overlap.Calls != 0) {
			t.Fatal("local scan did not reconcile against the combined CSV")
		}
		// MultipartReader installs a sentinel containing empty maps.
		if req.MultipartForm != nil && len(req.MultipartForm.File) != 0 {
			t.Fatal("multipart form was materialized")
		}
	}
	for _, test := range []struct {
		field string
		files []string
		code  int
	}{
		{"other", []string{one, two}, 422}, {"files", []string{one, "private-corrupt"}, 422}, {"files", nil, 422},
	} {
		req := multiRequest(t, a, test.field, test.files...)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != test.code || len(a.events) != 0 || strings.Contains(w.Body.String(), "private-") {
			t.Fatalf("unexpected invalid import result %d", w.Code)
		}
	}
	req := multiRequest(t, a, "files", one, two)
	req.Header.Del("X-Local-Key")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("multipart bypassed the local-only guard")
	}
}
