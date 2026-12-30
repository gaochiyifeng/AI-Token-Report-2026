package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// Only the locally built, shipped player can execute code. Nothing read
// from the network is interpreted as a script, stylesheet, or HTML.
//
//go:embed player/player.js
var playerScript []byte

//go:embed player/style.css
var playerStyles []byte

const playerPath = "/annual-2026/viewer/v6/"

// A separate loopback origin has no scan, filesystem, account or upload routes.
// It knows the address of its parent, never the parent's secret or the totals.
type playerServer struct {
	parent, host string
	srv          *http.Server
	files        map[string][]byte
	offline      bool
}

func mediaType(name string) string {
	switch path.Ext(name) {
	case ".mp3":
		return "audio/mpeg"
	case ".mp4":
		return "video/mp4"
	case ".webp":
		return "image/webp"
	}
	return ""
}

func downloadMedia(ctx context.Context, name string) ([]byte, error) {
	expected, ok := viewerFiles[name]
	if !ok || mediaType(name) == "" || !strings.HasPrefix(name, "/annual-2026/") || path.Clean(name) != name {
		return nil, rejected
	}
	req, err := http.NewRequestWithContext(ctx, "GET", site+name, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-store")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	const maxSize = 4 << 20
	if res.StatusCode != 200 || res.ContentLength > maxSize {
		return nil, rejected
	}
	// Most of the memory is used by the introductory film and voice tracks.
	// Avoid building and copying several large intermediate buffers when the
	// server gives a length. Still reject a longer or shorter response.
	var data []byte
	if res.ContentLength > 0 {
		var body bytes.Buffer
		body.Grow(int(res.ContentLength) + bytes.MinRead)
		n, readErr := body.ReadFrom(io.LimitReader(res.Body, res.ContentLength+1))
		if readErr != nil || n != res.ContentLength {
			return nil, rejected
		}
		data = body.Bytes()
	} else {
		data, err = io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	}
	if err != nil || len(data) > maxSize {
		return nil, rejected
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != expected {
		return nil, rejected
	}
	return data, nil
}

// One memory cache per helper process. The worker receives no report,
// user identifiers, API tokens, or model list. All viewers use the exact
// same asset list regardless of the selections made on the preview page.
type viewerMedia struct {
	mu       sync.Mutex
	verified map[string][]byte
	active   bool
}

type mediaStatus struct {
	Ready    bool `json:"ready"`
	Loading  bool `json:"loading"`
	Failed   bool `json:"failed"`
	Verified int  `json:"verified"`
	Total    int  `json:"total"`
}

// Polling never starts a network request. Only a watch or retry action calls
// prepare. No filenames or failure details are passed to the local page.
func (m *viewerMedia) status() mediaStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	ready := len(m.verified) == len(viewerFiles)
	return mediaStatus{
		Ready: ready, Loading: !ready && m.active,
		Failed:   !ready && !m.active && m.verified != nil,
		Verified: len(m.verified), Total: len(viewerFiles),
	}
}

// One in-flight batch per process. Retain verified files across retries and
// mode switches without ever persisting them to the user's filesystem.
func (m *viewerMedia) prepare() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active || len(m.verified) == len(viewerFiles) {
		return
	}
	if m.verified == nil {
		m.verified = make(map[string][]byte, len(viewerFiles))
	}
	m.active = true
	go m.fetch()
}

func (m *viewerMedia) fetch() {
	// This work outlives the status request. The text player is usable
	// throughout, even on connections too slow to finish in one attempt.
	timeout, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	defer func() {
		m.mu.Lock()
		m.active = false
		m.mu.Unlock()
	}()
	queue := make(chan string, len(viewerFiles))
	// Start the largest transfers first so a late movie or long voice track
	// cannot leave the other workers idle at the very end.
	large := [...]string{"/annual-2026/arrival.mp4", "/annual-2026/voices/remix1/lines.mp3",
		"/annual-2026/voices/remix1/sky.mp3", "/annual-2026/voices/remix1/solos.mp3"}
	for _, name := range large {
		if _, listed := viewerFiles[name]; listed && m.verified[name] == nil {
			queue <- name
		}
	}
	for name := range viewerFiles {
		if m.verified[name] == nil && !slices.Contains(large[:], name) {
			queue <- name
		}
	}
	close(queue)
	var wg sync.WaitGroup
	for range min(8, len(viewerFiles)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for name := range queue {
				if timeout.Err() != nil {
					return
				}
				data, err := downloadMedia(timeout, name)
				if err != nil {
					// Retire just this worker. One bad response no longer
					// discards unrelated transfers. A fully offline attempt
					// stops after at most one failure per worker.
					return
				}
				m.mu.Lock()
				m.verified[name] = data
				m.mu.Unlock()
			}
		}()
	}
	wg.Wait()
}

var errViewerNotReady = errors.New("动画素材尚未就绪")

func (a *app) startViewer(ctx context.Context, offline bool) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if a.viewer != nil && a.viewer.offline == offline {
		return "http://" + a.viewer.host, nil
	}
	var files map[string][]byte
	if !offline {
		a.media.mu.Lock()
		if len(a.media.verified) == len(viewerFiles) {
			// No further writes once the complete set is verified.
			files = a.media.verified
		}
		a.media.mu.Unlock()
		if files == nil {
			return "", errViewerNotReady
		}
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	a.stopViewer()
	v := &playerServer{parent: "http://" + a.host, host: ln.Addr().String(), files: files, offline: offline}
	v.srv = &http.Server{Handler: v, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	a.viewer = v
	a.viewerHost.Store(&v.host)
	go func() { _ = v.srv.Serve(ln) }()
	return "http://" + v.host, nil
}
func (a *app) stopViewer() {
	if a.viewer != nil {
		a.viewerHost.Store(nil)
		_ = a.viewer.srv.Close()
		a.viewer = nil
	}
}
func (v *playerServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; media-src 'self' blob:; img-src 'self' data: blob:; frame-ancestors "+v.parent+"; form-action 'none'; base-uri 'none'; object-src 'none'")
	if r.Host != v.host || (r.Method != "GET" && r.Method != "HEAD") || r.URL.RawPath != "" {
		w.WriteHeader(403)
		return
	}
	if r.URL.Path == "/" && r.URL.RawQuery == "" {
		h.Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="collector" content="%s"><title>AI Token Report</title><link rel="stylesheet" href="/annual-2026/viewer/v6/style.css"><script defer src="/annual-2026/viewer/v6/player.js"></script></head><body><div id="app"></div></body></html>`, v.parent)
		return
	}
	name := r.URL.Path
	if q := r.URL.RawQuery; q != "" && !(path.Ext(name) == ".mp3" && q == "v=5") && !(name == "/annual-2026/ernie.webp" && q == "v=4") {
		w.WriteHeader(404)
		return
	}
	var file []byte
	var mime string
	switch name {
	case playerPath + "player.js":
		file, mime = playerScript, "text/javascript; charset=utf-8"
	case playerPath + "style.css":
		file, mime = playerStyles, "text/css; charset=utf-8"
	default:
		file, mime = v.files[name], mediaType(name)
	}
	if len(file) == 0 || mime == "" {
		w.WriteHeader(404)
		return
	}
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Content-Type", mime)
	http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(file))
}
