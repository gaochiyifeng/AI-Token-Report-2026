package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

type staticRoundTrip func(*http.Request) (*http.Response, error)

func (f staticRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPlayerIsolationAndIntegrity(t *testing.T) {
	v := &playerServer{parent: "http://127.0.0.1:34229", host: "127.0.0.1:34230", files: map[string][]byte{"/annual-2026/arrival.mp4": []byte("abcdef")}}
	for _, r := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/", 200}, {"GET", "/annual-2026/arrival.mp4", 206},
		{"GET", "/local/config", 404}, {"POST", "/local/scan", 403},
		{"GET", "/local/viewer-status", 404}, {"POST", "/local/viewer-status", 403},
		{"GET", "/annual-2026/AI-Token-Report.exe", 404},
		{"GET", "/annual-2026/Starletter-2026.exe", 404},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(r.method, "http://"+v.host+r.path, nil)
		req.Header.Set("Range", "bytes=1-2")
		v.ServeHTTP(w, req)
		if w.Code != r.status || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors "+v.parent) || (w.Code == 206 && w.Body.String() != "bc") {
			t.Fatalf("unsafe response %v", r)
		}
	}
	old := client.Transport
	defer func() { client.Transport = old }()
	n := 0
	client.Transport = staticRoundTrip(func(r *http.Request) (*http.Response, error) {
		n++
		if r.Method != "GET" || r.URL.String() != site+"/annual-2026/host.webp" || r.Body != nil || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected remote request")
		}
		w := httptest.NewRecorder()
		_, _ = io.WriteString(w, "invalid script")
		return w.Result(), nil
	})
	for _, path := range []string{"/local/config", playerPath + "player.js", playerPath + "style.css", "/annual-2026/host.webp", "/annual-2026/host.webp?unknown=1"} {
		if _, err := downloadMedia(context.Background(), path); err == nil {
			t.Fatal("untrusted response accepted")
		}
	}
	if n != 1 {
		t.Fatal("unlisted file fetched")
	}
}

func TestViewerScriptsAreLocalOnly(t *testing.T) {
	for name := range viewerFiles {
		if mediaType(name) == "" {
			t.Fatalf("unexpected network asset: %s", name)
		}
	}
	v := &playerServer{host: "127.0.0.1:12345", parent: "http://127.0.0.1:12346", offline: true,
		files: map[string][]byte{playerPath + "player.js": []byte("remote"), "/other.js": []byte("remote")}}
	for _, tc := range []struct {
		path   string
		expect []byte
	}{
		{playerPath + "player.js", playerScript},
		{playerPath + "style.css", playerStyles},
		{playerPath + "player.js?x=secret", nil},
		{"/other.js", nil},
		{"/annual-2026/host.webp", nil},
	} {
		w := httptest.NewRecorder()
		v.ServeHTTP(w, httptest.NewRequest("GET", "http://"+v.host+tc.path, nil))
		if tc.expect == nil {
			if w.Code != 404 {
				t.Fatalf("unexpected player route: %s", tc.path)
			}
		} else if w.Code != 200 || len(tc.expect) < 1024 || !bytes.Equal(w.Body.Bytes(), tc.expect) {
			t.Fatalf("non-embedded player file: %s", tc.path)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self';") {
			t.Fatal("external scripts must be blocked")
		}
	}
}

func useFixtureMedia(t *testing.T, transport staticRoundTrip) {
	t.Helper()
	old, manifest := client.Transport, viewerFiles
	client.Transport = transport
	viewerFiles = map[string]string{"/annual-2026/host.webp": fmt.Sprintf("%x", sha256.Sum256([]byte("fixture")))}
	t.Cleanup(func() { client.Transport, viewerFiles = old, manifest })
}

func waitForMedia(t *testing.T, m *viewerMedia, expected mediaStatus) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		got := m.status()
		if got == expected {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("media status: got %+v, want %+v", got, expected)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestViewerLocalStatusAndPlayback(t *testing.T) {
	var requests atomic.Int32
	useFixtureMedia(t, func(r *http.Request) (*http.Response, error) {
		if requests.Add(1) == 1 {
			return nil, rejected
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("fixture")), ContentLength: 7}, nil
	})
	a := &app{host: "127.0.0.1:12345", key: random(32), events: map[string][]ai.Event{
		"chosen": {{Client: "codex", Model: "gpt-5", At: "2026-01-01T00:00:00Z", Input: 120}},
	}}
	defer a.stopViewer()
	start := map[string]bool{"start": true}
	report := map[string]any{"sessions": []string{"chosen"}}
	status := func(body any, expected mediaStatus) {
		t.Helper()
		raw := local(t, a, "viewer-status", body, 200)
		var got mediaStatus
		var fields map[string]any
		if json.Unmarshal([]byte(raw), &got) != nil || got != expected ||
			json.Unmarshal([]byte(raw), &fields) != nil || len(fields) != 5 {
			t.Fatalf("unexpected status %s, want %+v", raw, expected)
		}
	}
	for _, h := range []struct{ origin, key string }{
		{"null", a.key}, {"https://example.invalid", a.key}, {"http://" + a.host, "wrong"},
	} {
		req := httptest.NewRequest("POST", "http://"+a.host+"/local/viewer-status", strings.NewReader(`{"start":true}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", h.origin)
		req.Header.Set("X-Local-Key", h.key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatal("untrusted caller could start a media download")
		}
	}
	local(t, a, "viewer-status", map[string]any{"start": true, "path": "arbitrary"}, 400)
	local(t, a, "viewer-status", map[string]string{"start": "true"}, 400)
	local(t, a, "report", map[string]any{"sessions": []string{"chosen"}, "offline": "true"}, 400)
	local(t, a, "report", map[string]any{"sessions": []string{"stale"}, "offline": true}, 400)
	status(struct{}{}, mediaStatus{Total: 1})
	local(t, a, "report", report, 409)
	if a.viewer != nil || requests.Load() != 0 {
		t.Fatal("automatic fallback or media download without a start action")
	}
	play := func(offline bool) {
		t.Helper()
		report["offline"] = offline
		raw := local(t, a, "report", report, 200)
		var response struct {
			Offline *bool
			Origin  string
			Report  struct{ Totals struct{ Tokens int } }
		}
		if json.Unmarshal([]byte(raw), &response) != nil || response.Offline == nil || *response.Offline != offline ||
			a.viewer == nil || a.viewer.offline != offline || response.Origin != "http://"+a.viewer.host ||
			response.Report.Totals.Tokens != 120 || strings.Contains(raw, "chosen") {
			t.Fatalf("unexpected playback response %s", raw)
		}
	}
	local(t, a, "viewer-status", start, 200)
	failed := mediaStatus{Failed: true, Total: 1}
	waitForMedia(t, &a.media, failed)
	status(struct{}{}, failed)
	play(true)
	textPlayer := a.viewer
	report["offline"] = false
	local(t, a, "report", report, 409)
	if a.viewer != textPlayer || requests.Load() != 1 {
		t.Fatal("a failed switch must preserve the selected player without implicit retries")
	}
	local(t, a, "viewer-status", start, 200)
	ready := mediaStatus{Ready: true, Verified: 1, Total: 1}
	waitForMedia(t, &a.media, ready)
	status(struct{}{}, ready)
	if a.viewer != textPlayer {
		t.Fatal("download completion interrupted the chosen text player")
	}
	play(false)
	local(t, a, "stop-viewer", struct{}{}, 200)
	if a.viewer != nil {
		t.Fatal("player not stopped")
	}
	status(start, ready)
	play(false)
	if requests.Load() != 2 {
		t.Fatal("unexpected repeated media requests")
	}
}

func TestViewerMediaLengthAndIntegrity(t *testing.T) {
	var length int64
	useFixtureMedia(t, func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("fixture")), ContentLength: length}, nil
	})
	for _, n := range []int64{-1, 6, 7, 8, 4<<20 + 1} {
		length = n
		data, err := downloadMedia(context.Background(), "/annual-2026/host.webp")
		if n == -1 || n == 7 {
			if err != nil || string(data) != "fixture" {
				t.Fatalf("rejected correct content, length %d", n)
			}
		} else if err == nil || data != nil {
			t.Fatalf("accepted invalid length %d", n)
		}
	}
}

func TestViewerOfflineRetryAndMemoryReuse(t *testing.T) {
	var requests atomic.Int32
	useFixtureMedia(t, func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch requests.Add(1) {
		case 1:
			return nil, rejected
		case 2:
			_, _ = io.WriteString(w, "tampered")
		default:
			_, _ = io.WriteString(w, "fixture")
		}
		return w.Result(), nil
	})
	a := &app{host: "127.0.0.1:12345"}
	defer a.stopViewer()
	waitForMedia(t, &a.media, mediaStatus{Total: 1})
	if _, err := a.startViewer(context.Background(), true); err != nil || !a.viewer.offline || requests.Load() != 0 {
		t.Fatal("explicit offline viewing must not start a download")
	}
	for range 2 {
		a.media.prepare()
		waitForMedia(t, &a.media, mediaStatus{Total: 1, Failed: true})
		if _, err := a.startViewer(context.Background(), false); err != errViewerNotReady || !a.viewer.offline || len(a.viewer.files) > 0 {
			t.Fatal("failed animation attempt must not interrupt the offline player")
		}
	}
	for range 2 {
		a.media.prepare()
		waitForMedia(t, &a.media, mediaStatus{Total: 1, Verified: 1, Ready: true})
		origin, err := a.startViewer(context.Background(), false)
		if err != nil || !strings.HasPrefix(origin, "http://127.0.0.1:") || a.viewer.offline || len(a.viewer.files) != 1 {
			t.Fatal("a complete manifest should open the animation player")
		}
		a.stopViewer()
	}
	if _, err := a.startViewer(context.Background(), true); err != nil || !a.viewer.offline || a.viewer.files != nil {
		t.Fatal("honor a text-only selection even if all images are ready")
	}
	if requests.Load() != 3 {
		t.Fatalf("warm cache fetched %d times", requests.Load())
	}
}

func TestViewerSlowMediaWaitsForExplicitChoice(t *testing.T) {
	var requests atomic.Int32
	proceed := make(chan struct{})
	useFixtureMedia(t, func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		w := httptest.NewRecorder()
		if r.URL.Path == "/annual-2026/arrival.mp4" {
			select {
			case <-proceed:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			_, _ = io.WriteString(w, "movie")
		} else {
			_, _ = io.WriteString(w, "fixture")
		}
		return w.Result(), nil
	})
	viewerFiles["/annual-2026/arrival.mp4"] = fmt.Sprintf("%x", sha256.Sum256([]byte("movie")))
	a := &app{host: "127.0.0.1:12345"}
	defer a.stopViewer()
	defer func() {
		close(proceed)
		waitForMedia(t, &a.media, mediaStatus{Total: 2, Verified: 2, Ready: true})
		if requests.Load() != 2 || a.viewer == nil || !a.viewer.offline {
			t.Error("duplicate request or unrequested automatic mode switch")
		}
	}()
	start := time.Now()
	for range 10 {
		a.media.prepare()
		waitForMedia(t, &a.media, mediaStatus{Total: 2, Verified: 1, Loading: true})
		if _, err := a.startViewer(context.Background(), false); err != errViewerNotReady || a.viewer != nil {
			t.Fatal("slow network should wait without starting the text player")
		}
	}
	if _, err := a.startViewer(context.Background(), true); err != nil || !a.viewer.offline || len(a.viewer.files) != 0 {
		t.Fatal("offline action must be immediate and cannot expose partial files")
	}
	if time.Since(start) > time.Second {
		t.Error("blocked on slow assets")
	}
}

func TestViewerPartialCacheNeverExposed(t *testing.T) {
	const host = "/annual-2026/host.webp"
	const film = "/annual-2026/arrival.mp4"
	var calls, images atomic.Int32
	failed := make(chan struct{})
	useFixtureMedia(t, func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch {
		case r.URL.Path == host:
			images.Add(1)
			select {
			case <-failed:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			_, _ = io.WriteString(w, "fixture")
		case calls.Add(1) == 1:
			close(failed)
			_, _ = io.WriteString(w, "tampered")
		default:
			_, _ = io.WriteString(w, "movie")
		}
		return w.Result(), nil
	})
	viewerFiles[film] = fmt.Sprintf("%x", sha256.Sum256([]byte("movie")))
	a := &app{host: "127.0.0.1:12345"}
	defer a.stopViewer()
	a.media.prepare()
	waitForMedia(t, &a.media, mediaStatus{Total: 2, Verified: 1, Failed: true})
	if _, err := a.startViewer(context.Background(), false); err != errViewerNotReady || a.viewer != nil {
		t.Fatal("published an incomplete set")
	}
	for range 10 {
		if s := a.media.status(); !s.Failed || s.Loading || s.Verified != 1 {
			t.Fatal("polling must not trigger a retry")
		}
	}
	a.media.prepare()
	waitForMedia(t, &a.media, mediaStatus{Total: 2, Verified: 2, Ready: true})
	if _, err := a.startViewer(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if got := a.viewer.files; string(got[host]) != "fixture" || string(got[film]) != "movie" || calls.Load() != 2 || images.Load() != 1 {
		t.Fatalf("failed to reuse the previously verified image: %v", got)
	}
}

func TestViewerBoundedPriorityQueue(t *testing.T) {
	first := make(chan string, 24)
	proceed := make(chan struct{})
	useFixtureMedia(t, func(r *http.Request) (*http.Response, error) {
		first <- r.URL.Path
		select {
		case <-proceed:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		return &http.Response{StatusCode: 200, ContentLength: 7, Body: io.NopCloser(strings.NewReader("fixture"))}, nil
	})
	film := "/annual-2026/arrival.mp4"
	sum := viewerFiles["/annual-2026/host.webp"]
	viewerFiles[film] = sum
	for i := range 14 {
		viewerFiles[fmt.Sprintf("/annual-2026/cast/test%d.webp", i)] = sum
	}
	var m viewerMedia
	m.prepare()
	defer func() {
		close(proceed)
		waitForMedia(t, &m, mediaStatus{Total: 16, Verified: 16, Ready: true})
		if len(first) != 8 {
			t.Errorf("expected eight more requests, got %d", len(first))
		}
	}()
	seen := make(map[string]bool)
	for range 8 {
		select {
		case name := <-first:
			seen[name] = true
		case <-time.After(time.Second):
			t.Fatal("first batch did not start")
		}
	}
	m.prepare()
	if len(seen) != 8 || len(first) != 0 || !seen[film] {
		t.Fatal("unexpected first batch or duplicate downloads")
	}
}
