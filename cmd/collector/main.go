// The application only listens on a random loopback port. The browser never
// receives paths, request fingerprints, the batch payload or its upload token.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
	"ccapis.xyz/starletter/internal/scan"
)

//go:embed ui/*
var ui embed.FS

const year = 2026
const site = "https://ccapis.xyz"
const apiRoot = "/api/v1/annual-report/2026/import/"

type app struct {
	host, key, home string
	mu              sync.Mutex
	events          map[string][]ai.Event
	aliases         map[string]string
	sessionAlias    map[string]string
	ticket          ai.Ticket
	device          func(context.Context) string
	bound           bool
	night           map[string]scan.NightStats
	viewer          *playerServer
	viewerHost      atomic.Pointer[string]
	media           viewerMedia
	cancel          context.CancelFunc
}

func random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("系统随机数不可用")
	}
	return hex.EncodeToString(b)
}

func main() {
	headless := flag.Bool("no-browser", false, "仅在终端打印一次性本机地址")
	if runtime.GOOS == "darwin" && len(os.Args) == 2 && strings.HasPrefix(os.Args[1], "-psn_") {
		os.Args = os.Args[:1]
	}
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	a := &app{key: random(32), cancel: cancel, device: localDeviceDigest}
	var err error
	a.home, err = os.UserHomeDir()
	if err != nil || a.home == "" {
		fmt.Fprintln(os.Stderr, "无法初始化本机工作目录。")
		return
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, "无法启动本机预览，请检查本机回环网络。")
		return
	}
	a.host = ln.Addr().String()
	defer func() { a.mu.Lock(); defer a.mu.Unlock(); a.stopViewer() }()
	srv := &http.Server{
		Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 3 * time.Minute,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	url := "http://" + a.host + "/#" + a.key
	// The embedded view waits for its first navigation before showing the
	// window. Start serving first so that navigation can actually complete.
	go func() {
		_ = srv.Serve(ln)
		cancel()
	}()
	if *headless || a.openDesktop(ctx, url) != nil && ctx.Err() == nil {
		fmt.Println(url)
	}
	<-ctx.Done()
	shutdown, done := context.WithTimeout(context.Background(), 4*time.Second)
	defer done()
	_ = srv.Shutdown(shutdown)
}

func fail(w http.ResponseWriter, status int, msg string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; script-src 'self'; style-src 'self'; connect-src 'self'; frame-src http://127.0.0.1:*; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	if r.Host != a.host || r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if r.Method == "GET" {
		name := map[string]string{"/": "index.html", "/app.js": "app.js", "/style.css": "style.css", "/host.png": "host.png", "/favicon.ico": "host.png"}[r.URL.Path]
		if name == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		data, err := ui.ReadFile("ui/" + name)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "text/javascript; charset=utf-8", "style.css": "text/css; charset=utf-8", "host.png": "image/png"}[name])
		_, _ = w.Write(data)
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	multiCSV := r.URL.Path == "/local/scan-files"
	csvScan := multiCSV || r.URL.Path == "/local/scan-csv"
	want := "application/json"
	if multiCSV {
		want = "multipart/form-data"
	} else if csvScan {
		want = "text/csv"
	}
	if r.Method != "POST" || mt != want || r.Header.Get("Origin") != "http://"+a.host ||
		subtle.ConstantTimeCompare([]byte(a.key), []byte(r.Header.Get("X-Local-Key"))) != 1 {
		fail(w, 403, "本机验证失效，请重新打开助手。")
		return
	}
	if r.URL.Path == "/local/quit" {
		_, _ = io.WriteString(w, "{}")
		time.AfterFunc(300*time.Millisecond, a.cancel)
		return
	}
	if !a.mu.TryLock() {
		fail(w, 409, "正在处理上一步，请稍候。")
		return
	}
	defer a.mu.Unlock()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20))
	dec.DisallowUnknownFields()
	read := func(dst any) bool {
		if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
			fail(w, 400, "请检查所选内容。")
			return false
		}
		return true
	}
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	bound := func() {
		a.bound = true
		w.WriteHeader(http.StatusConflict)
		reply(map[string]any{"error": alreadyBound.Error(), "bound": true})
	}
	switch r.URL.Path {
	case "/local/config":
		reply(map[string]any{"server": site, "year": year})
	case "/local/scan", "/local/scan-csv", "/local/scan-files":
		var input struct {
			Clients []string `json:"clients"`
		}
		a.events, a.ticket, a.aliases = nil, ai.Ticket{}, nil
		if csvScan {
			if s := r.Header.Get("X-Local-Clients"); s != "" {
				input.Clients = strings.Split(s, ",")
			}
		} else if !read(&input) {
			return
		}
		if len(input.Clients) == 0 && !csvScan || len(input.Clients) > 32 {
			fail(w, 400, "需要选择客户端。")
			return
		}
		for _, id := range input.Clients {
			if !ai.ValidClient(id) {
				fail(w, 422, "不支持的客户端。")
				return
			}
			if id == "magpie_daily" {
				fail(w, 400, "请通过文件选择器导入用量 CSV。")
				return
			}
		}
		var result, auto scan.Result
		if len(input.Clients) > 0 {
			var err error
			auto, err = scan.Run(a.home, year, input.Clients)
			if err != nil {
				fail(w, 422, "读取失败，请确认客户端目录可用且位于本机。")
				return
			}
		}
		if multiCSV {
			var err error
			result, err = scanFiles(w, r, year, &auto)
			if err != nil {
				fail(w, 422, err.Error())
				return
			}
		} else if csvScan {
			const maxCSV = 1 << 30
			if r.ContentLength > maxCSV {
				fail(w, 413, "本机导入文件不能超过 1 GiB。")
				return
			}
			var err error
			result, err = scan.ReadUsageCSV(http.MaxBytesReader(w, r.Body, maxCSV), year, &auto)
			if err != nil {
				fail(w, 422, err.Error())
				return
			}
		}
		if len(input.Clients) > 0 {
			if !csvScan {
				auto.Reconcile()
				result = auto
			} else {
				result.Files += auto.Files
				result.Duplicates += auto.Duplicates
				result.Skipped += auto.Skipped
				result.Events = append(result.Events, auto.Events...)
				result.Warnings = append(result.Warnings, auto.Warnings...)
				if result.Hints == nil {
					result.Hints = map[string]scan.ModelHint{}
				}
				for id, hint := range auto.Hints {
					hint.Key = "local-" + hint.Key
					result.Hints[id] = hint
				}
			}
		}
		a.night = result.Night
		reply(a.preview(result))
	case "/local/model":
		var in struct {
			Alias string `json:"alias"`
			Model string `json:"model"`
		}
		if !read(&in) {
			return
		}
		if a.aliases[in.Alias] == "" {
			fail(w, 400, "记录已更新，请重新扫描。")
			return
		}
		model := strings.ToLower(strings.TrimSpace(in.Model))
		if model == "" {
			model = "unknown"
		} else if ai.SafeModel(model) == "unknown" {
			model = "custom-" + model
			if !ai.ValidUploadModel(model) {
				fail(w, 400, "请使用 1 至 36 位英文字母、数字、点或短横线，开头用字母或数字。")
				return
			}
		}
		a.aliases[in.Alias] = model
		reply(map[string]string{"model": model})
	case "/local/viewer-status":
		var body struct {
			Start bool `json:"start"`
		}
		if !read(&body) {
			return
		}
		if body.Start {
			a.media.prepare()
		}
		reply(a.media.status())
	case "/local/stop-viewer":
		a.stopViewer()
		reply(struct{}{})
	case "/local/report":
		var body struct {
			Sessions []string `json:"sessions"`
			Offline  bool     `json:"offline"`
		}
		if !read(&body) {
			return
		}
		report := a.report(body.Sessions)
		if report == nil {
			fail(w, 400, "请重新选择要观看的记录。")
			return
		}
		origin, err := a.startViewer(r.Context(), body.Offline)
		if err == errViewerNotReady {
			fail(w, 409, "动画素材尚未就绪，请继续加载或选择星空版。")
			return
		}
		if err != nil {
			fail(w, 502, "无法打开本机年报窗口，请重启助手再试。")
			return
		}
		reply(map[string]any{"origin": origin, "report": report, "offline": a.viewer.offline})
	case "/local/pair":
		var body ai.Exchange
		if !read(&body) {
			return
		}
		if len(a.events) == 0 || len(body.Code) > 40 {
			fail(w, 400, "请先扫描有效的记录，并核对配对码。")
			return
		}
		body.Code = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(body.Code)))
		if len(body.Code) != 12 || strings.Trim(body.Code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
			fail(w, 400, "请核对 12 位配对码。")
			return
		}
		a.ticket = ai.Ticket{}
		var t ai.Ticket
		if a.send(r.Context(), "exchange", body, "", &t) != nil || t.Token == "" || t.Account == "" || !t.ExpiresAt.After(time.Now()) {
			fail(w, 401, "配对失败。请检查网络、网站是否启用导入及配对码是否有效。")
			return
		}
		a.ticket = t
		a.bound = false
		reply(map[string]any{"account": t.Account, "expiresAt": t.ExpiresAt})
	case "/local/upload":
		var body struct {
			Sessions []string `json:"sessions"`
			Consent  bool     `json:"consent"`
		}
		if !read(&body) {
			return
		}
		if !body.Consent {
			fail(w, 400, "请核对接收账号，并确认同意上传。")
			return
		}
		if a.ticket.Token == "" || !a.ticket.ExpiresAt.After(time.Now()) {
			fail(w, 401, "请重新配对。")
			return
		}
		batch := ai.Upload{Year: year}
		if !a.selected(body.Sessions, func(e ai.Event) {
			if e.Client == "magpie_daily" {
				info := a.night[e.ID]
				e.NightRequests, e.Late = info.Requests, info.Late
			}
			batch.Events = append(batch.Events, e)
		}) {
			fail(w, 400, "选中的记录已变更，请重新预览。")
			return
		}
		if len(batch.Events) == 0 || len(batch.Events) > 250000 {
			fail(w, 413, "请选择 1 至 250,000 条记录。需要更新时，请先在网站删除本机原批次。")
			return
		}
		// Read the system identifier only after consent. No browser input
		// can supply or override the digest and it is never echoed back.
		if a.device == nil || a.bound {
			fail(w, 422, "无法验证本机，请重新打开助手。")
			return
		}
		batch.Device = a.device(r.Context())
		if batch.Device == "" {
			fail(w, 422, "无法读取本机设备标识，尚未发送用量。你仍可以在本机查看统计。")
			return
		}
		var status ai.Status
		token := a.ticket.Token
		a.ticket = ai.Ticket{}
		err := a.send(r.Context(), "upload", batch, token, &status)
		if err == alreadyBound {
			bound()
			return
		}
		if err != nil {
			fail(w, 502, "未收到有效回执。请先在网站刷新记录，确认未上传成功后再重新配对。")
			return
		}
		a.bound = true
		reply(status)
	default:
		fail(w, 404, "页面不存在。")
	}
}
