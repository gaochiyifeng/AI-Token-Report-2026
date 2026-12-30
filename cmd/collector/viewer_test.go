package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type staticRoundTrip func(*http.Request) (*http.Response, error)

func (f staticRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPlayerIsolationAndIntegrity(t *testing.T) {
	v := &playerServer{parent: "http://127.0.0.1:34229", host: "127.0.0.1:34230", files: map[string][]byte{"/annual-2026/arrival.mp4": []byte("abcdef")}}
	for _, r := range []struct {
		method, path string
		status       int
	}{{"GET", "/", 200}, {"GET", "/annual-2026/arrival.mp4", 206}, {"GET", "/local/config", 404}, {"POST", "/local/scan", 403}, {"GET", "/annual-2026/Starletter-2026.exe", 404}} {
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
	for _, offline := range []bool{true, true, false, false} {
		origin, err := a.startViewer(context.Background())
		if err != nil || !strings.HasPrefix(origin, "http://127.0.0.1:") || a.viewer.offline != offline {
			t.Fatalf("unexpected fallback state: %v %v", err, offline)
		}
		if ready := a.media.status()["ready"]; ready == offline {
			t.Fatal("inconsistent cache readiness")
		}
		if offline && len(a.viewer.files) != 0 {
			t.Fatal("incomplete media visible")
		}
		a.stopViewer()
	}
	if requests.Load() != 3 {
		t.Fatalf("warm cache fetched %d times", requests.Load())
	}
}

func TestViewerSlowMediaReturnsEarlyAndFinishesInBackground(t *testing.T) {
	var requests atomic.Int32
	proceed := make(chan struct{})
	useFixtureMedia(t, func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		select {
		case <-proceed:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		w := httptest.NewRecorder()
		_, _ = io.WriteString(w, "fixture")
		return w.Result(), nil
	})
	var m viewerMedia
	start := time.Now()
	for range 2 {
		if m.load(context.Background(), 15*time.Millisecond) != nil || !m.status()["loading"] {
			t.Error("slow network should use the local-only player")
		}
	}
	close(proceed)
	if time.Since(start) > time.Second {
		t.Error("blocked on slow assets")
	}
	if got := m.load(context.Background(), time.Second); string(got["/annual-2026/host.webp"]) != "fixture" || requests.Load() != 1 {
		t.Fatalf("unexpected cache after background completion: %v %d", got, requests.Load())
	}
}

func TestViewerPartialCacheNeverExposed(t *testing.T) {
	const host = "/annual-2026/host.webp"
	const film = "/annual-2026/arrival.mp4"
	var calls atomic.Int32
	useFixtureMedia(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != film {
			t.Errorf("downloaded a cached asset: %s", r.URL.Path)
		}
		w := httptest.NewRecorder()
		if calls.Add(1) == 1 {
			_, _ = io.WriteString(w, "tampered")
		} else {
			_, _ = io.WriteString(w, "movie")
		}
		return w.Result(), nil
	})
	viewerFiles[film] = fmt.Sprintf("%x", sha256.Sum256([]byte("movie")))
	m := viewerMedia{verified: map[string][]byte{host: []byte("fixture")}}
	if m.load(context.Background(), time.Second) != nil || m.status()["ready"] {
		t.Fatal("published an incomplete set")
	}
	if got := m.load(context.Background(), time.Second); string(got[host]) != "fixture" || string(got[film]) != "movie" || calls.Load() != 2 {
		t.Fatalf("failed to reuse the previously verified image: %v", got)
	}
}
