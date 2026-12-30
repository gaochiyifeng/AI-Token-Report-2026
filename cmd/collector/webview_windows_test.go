package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

func TestWebViewPolicy(t *testing.T) {
	for _, uri := range []string{site + "/", site + "/annual-report", "https://github.com/gaochiyifeng/AI-Token-Report-2026"} {
		if !approvedLink(uri) {
			t.Errorf("expected official link %q", uri)
		}
	}
	for _, uri := range []string{site + "/?token=x", site + ".example/", site + "@example.test/", "https://user@ccapis.xyz/", "https://github.com/", "file:///example", "javascript:void(0)", "http://ccapis.xyz/"} {
		if approvedLink(uri) {
			t.Errorf("unexpected link %q", uri)
		}
	}
	v := &nativeView{app: &app{host: "127.0.0.1:1000"}}
	player := "127.0.0.1:2000"
	v.app.viewerHost.Store(&player)
	root := "http://" + player + "/"
	for _, uri := range []string{"http://127.0.0.1:1000/app.js", root, root + "file.webp", "blob:" + root + "demo"} {
		if !v.allowResource(uri) {
			t.Errorf("expected local resource %q", uri)
		}
	}
	for _, uri := range []string{site + "/", "file:///example", root[:len(root)-1] + "@example.test/", "http://127.0.0.1:10001/", "http://127.0.0.1:2001/", "blob:http://127.0.0.1:1000/demo"} {
		if v.allowResource(uri) {
			t.Errorf("unexpected local resource %q", uri)
		}
	}
	for _, file := range []struct {
		uri, mime, name string
		ok              bool
	}{
		{"blob:" + root + "id", "image/png", "竖版.png", true},
		{"blob:" + root + "id", "video/mp4; codecs=avc1", "page.mp4", true},
		{"blob:" + root + "id", "video/webm", "page.webm", true},
		{"blob:" + root + "id", "image/png", "page.png.exe", false},
		{"blob:" + root + "id", "text/html", "page.png", false},
		{root + "page.png", "image/png", "page.png", false},
		{"blob:http://127.0.0.1:2001/id", "image/png", "page.png", false},
	} {
		if v.allowExport(file.uri, file.mime, file.name) != file.ok {
			t.Errorf("unexpected export decision: %v", file)
		}
	}
	v.app.viewerHost.Store(nil)
	if v.allowResource(root) || v.allowExport("blob:"+root+"id", "image/png", "photo.png") {
		t.Fatal("stopped player still trusted")
	}
}

func hiddenWebView(t *testing.T, a *app, ready <-chan bool, afterLoad func(*nativeView) error) {
	t.Helper()
	if runtime.GOARCH != "amd64" {
		t.Skip("the native host targets Windows x64")
	}
	if version, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || version == "" {
		t.Skip("WebView2 runtime unavailable")
	}
	folder := filepath.Join(t.TempDir(), "WebView2")
	// On Windows the sandboxed child processes briefly hold profile locks
	// after the last controller closes. Only remove this test's own directory.
	t.Cleanup(func() {
		deadline := time.Now().Add(6 * time.Second)
		for {
			if err := os.RemoveAll(folder); err == nil {
				return
			} else if time.Now().After(deadline) {
				t.Error(err)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var initialized bool
	var received atomic.Bool
	err := runHost(ctx, func(hwnd uintptr) (func(), func(), error) {
		v := &nativeView{hwnd: hwnd, app: a, url: "http://" + a.host + "/#" + a.key}
		resize, closeView, err := v.attach(ctx, folder)
		if err != nil {
			return resize, closeView, err
		}
		if windows.IsWindowVisible(windows.HWND(hwnd)) || !v.ready {
			t.Error("expected a hidden initialized WebView2")
		}
		settings, err := viewSettings(v.view)
		if err != nil {
			return resize, closeView, err
		}
		defer settings.release()
		for _, getter := range []int{5, 7, 9, 11, 13, 15, 19, 23, 25, 27} {
			var value int32 = 1
			if err := settings.call(getter, uintptr(unsafe.Pointer(&value))); err != nil || value != 0 {
				t.Errorf("privacy setting %d: got %d (%v)", getter, value, err)
			}
		}
		if afterLoad != nil {
			if err := afterLoad(v); err != nil {
				return resize, closeView, err
			}
		}
		initialized = true
		go func() {
			select {
			case result := <-ready:
				received.Store(result)
				cancel()
			case <-ctx.Done():
			}
		}()
		return resize, closeView, nil
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !initialized || ctx.Err() != context.Canceled || !received.Load() {
		t.Fatalf("WebView2 initialized=%v, received=%v, context=%v", initialized, received.Load(), ctx.Err())
	}
}

func TestWebViewHiddenApplication(t *testing.T) {
	a := &app{key: random(32), home: t.TempDir()}
	ready := make(chan bool, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			a.ServeHTTP(w, r)
			return
		}
		if r.URL.Path != "/local/config" {
			http.Error(w, "unexpected route", 403)
			t.Error("unexpected non-config request")
			return
		}
		result := httptest.NewRecorder()
		a.ServeHTTP(result, r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(result.Code)
		_, _ = w.Write(result.Body.Bytes())
		select {
		case ready <- result.Code == 200:
		default:
		}
	}))
	a.host = srv.Listener.Addr().String()
	srv.Start()
	defer srv.Close()
	hiddenWebView(t, a, ready, nil)
}

func viewFixture(handler http.HandlerFunc) *httptest.Server {
	srv := httptest.NewUnstartedServer(handler)
	srv.Start()
	return srv
}

func TestWebViewHiddenPlayer(t *testing.T) {
	var leaked, loaded atomic.Bool
	other := viewFixture(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true); w.WriteHeader(200) })
	defer other.Close()
	player := viewFixture(func(w http.ResponseWriter, r *http.Request) {
		loaded.Store(true)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!doctype html><script>parent.postMessage('ready','*')</script>`)
	})
	defer player.Close()
	ready := make(chan bool, 1)
	srv := viewFixture(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, `<!doctype html><script>
                const frame=new Promise(resolve=>window.onmessage=e=>{if(e.data==='ready')resolve()});
                Promise.all([frame,fetch('%s/blocked',{mode:'no-cors'}).catch(()=>{})]).then(()=>fetch('/done'))
                </script><iframe src="%s/"></iframe><iframe src="%s/"></iframe>`, other.URL, player.URL, other.URL)
		case "/done":
			select {
			case ready <- loaded.Load() && !leaked.Load():
			default:
			}
		}
	})
	defer srv.Close()
	a := &app{key: random(32), host: srv.Listener.Addr().String()}
	host := player.Listener.Addr().String()
	a.viewerHost.Store(&host)
	hiddenWebView(t, a, ready, nil)
	if leaked.Load() {
		t.Error("contacted an unauthorized local origin")
	}
}

func TestWebViewHiddenExport(t *testing.T) {
	ready := make(chan bool, 1)
	armed := make(chan struct{})
	player := viewFixture(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/armed" {
			select {
			case <-armed:
				w.WriteHeader(200)
			case <-r.Context().Done():
			}
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!doctype html><script>
		    fetch('/armed').then(r=>{if (r.ok) document.createElement('canvas').toBlob(blob=>{
		        const link=document.createElement('a')
		        link.href=URL.createObjectURL(blob)
		        link.download='fixture.png'
		        document.body.appendChild(link)
		        link.click()
		    },'image/png')})
		    </script>`)
	})
	defer player.Close()
	srv := viewFixture(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<!doctype html><iframe sandbox="allow-scripts allow-same-origin allow-downloads" src="%s/"></iframe>`, player.URL)
	})
	defer srv.Close()
	a := &app{key: random(32), host: srv.Listener.Addr().String()}
	host := player.Listener.Addr().String()
	a.viewerHost.Store(&host)
	hiddenWebView(t, a, ready, func(v *nativeView) error {
		ext, err := v.view.query("{20d02d59-6df2-42dc-bd06-f98a694b1302}")
		if err != nil {
			return err
		}
		defer ext.release()
		// Observe the production handler's decision, then always cancel before
		// the runtime can display a dialog or save anything to Downloads.
		err = subscribe[downloadStarted](ext, 75, func(args *webObject) {
			allowed := !args.flag(4)
			err := errors.Join(args.call(5, 1), args.call(9, 1))
			select {
			case ready <- allowed && err == nil:
			default:
			}
		})
		if err == nil {
			close(armed)
		}
		return err
	})
}
