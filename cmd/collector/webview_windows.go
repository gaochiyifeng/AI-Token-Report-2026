package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/combridge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

// Use the pure Go loader and reference-counted callbacks. The high-level
// wrapper exits the process on startup errors, preventing browser fallback.
// Vtable indices below are the full inherited method order in Microsoft's
// WebView2.h, including IUnknown. QueryInterface gates each newer interface.
// The x64 ABI passes a 16-byte RECT by reference. Other architectures use the
// regular browser path until they have their own tested calling convention.
type webObject struct{ table *[76]uintptr }

//go:uintptrescapes
func (o *webObject) call(method int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.table[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(hr) < 0 {
		return fmt.Errorf("WebView2 method %d: %08x", method, uint32(hr))
	}
	return nil
}
func (o *webObject) release() { combridge.IUnknownFromPointer(unsafe.Pointer(o)).Release() }
func (o *webObject) query(id string) (*webObject, error) {
	guid, err := windows.GUIDFromString(id)
	if err != nil {
		return nil, err
	}
	var out *webObject
	err = o.call(0, uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&out)))
	return checkedObject(out, err)
}

func (o *webObject) object(method int) (*webObject, error) {
	var out *webObject
	err := o.call(method, uintptr(unsafe.Pointer(&out)))
	return checkedObject(out, err)
}

func checkedObject(out *webObject, err error) (*webObject, error) {
	if err != nil {
		return nil, err
	}
	if out == nil {
		return nil, errors.New("missing WebView2 interface")
	}
	return out, nil
}
func (o *webObject) text(method int) string {
	var s *uint16
	if o.call(method, uintptr(unsafe.Pointer(&s))) != nil || s == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(s))
	return windows.UTF16PtrToString(s)
}
func (o *webObject) flag(method int) bool {
	var b int32
	return o.call(method, uintptr(unsafe.Pointer(&b))) == nil && b != 0
}

type controllerReady func(uintptr, *webObject)
type navigationStarted func(*webObject)
type navigationFinished func(*webObject)
type newWindowRequested func(*webObject)
type permissionRequested func(*webObject)
type resourceRequested func(*webObject)
type downloadStarted func(*webObject)

func registerViewEvent[T ~func(*webObject)](id string) {
	combridge.RegisterVTable[combridge.IUnknown, T](id, func(this, _ uintptr, args *webObject) uintptr {
		if fn := combridge.Resolve[T](this); fn != nil && args != nil {
			fn(args)
		}
		return 0
	})
}
func init() {
	combridge.RegisterVTable[combridge.IUnknown, controllerReady]("{6c4819f3-c9b7-4260-8127-c9f5bde7f68c}",
		func(this, hr uintptr, c *webObject) uintptr {
			if fn := combridge.Resolve[controllerReady](this); fn != nil {
				fn(hr, c)
			}
			return 0
		})
	registerViewEvent[navigationStarted]("{9adbe429-f36d-432b-9ddc-f8881fbd76e3}")
	registerViewEvent[navigationFinished]("{d33a35bf-1c49-4f98-93ab-006e0533fe1c}")
	registerViewEvent[newWindowRequested]("{d4c185fe-c81c-4989-97af-2d3fa7ab5651}")
	registerViewEvent[permissionRequested]("{15e1c6a3-c72a-4df3-91d7-d097fbec6bfd}")
	registerViewEvent[resourceRequested]("{ab00b74c-15f1-4646-80e8-e76341d25d71}")
	registerViewEvent[downloadStarted]("{efedc989-c396-41ca-83f7-07f845a55724}")
}
func subscribe[T ~func(*webObject)](obj *webObject, method int, fn T) error {
	handler := combridge.New(fn)
	defer handler.Close()
	var token int64
	return obj.call(method, handler.Ref(), uintptr(unsafe.Pointer(&token)))
}

type nativeView struct {
	hwnd                  uintptr
	app                   *app
	url                   string
	env, controller, view *webObject
	client                windows.Rect
	ready, closed         bool
	err                   error
}

func (v *nativeView) EnvironmentCompleted(hr webviewloader.HRESULT, env *webviewloader.ICoreWebView2Environment) webviewloader.HRESULT {
	if v.closed {
		return 0
	}
	if hr < 0 || env == nil {
		v.err = fmt.Errorf("WebView2 environment: %08x", uint32(hr))
		return 0
	}
	env.AddRef()
	v.env = (*webObject)(unsafe.Pointer(env))
	v.err = v.createController()
	return 0
}
func (v *nativeView) createController() error {
	// ICoreWebView2Environment10
	ext, err := v.env.query("{ee0eb9df-6f12-46ce-b53f-3f47b9c928e0}")
	if err != nil {
		return err
	}
	defer ext.release()
	opts, err := ext.object(20) // CreateCoreWebView2ControllerOptions
	if err != nil {
		return err
	}
	defer opts.release()
	if err := opts.call(6, 1); err != nil {
		return err
	} // put_IsInPrivateModeEnabled
	handler := combridge.New(controllerReady(func(hr uintptr, c *webObject) {
		if v.closed {
			return
		}
		if int32(hr) < 0 || c == nil {
			v.err = fmt.Errorf("WebView2 controller: %08x", uint32(hr))
			return
		}
		combridge.IUnknownFromPointer(unsafe.Pointer(c)).AddRef()
		v.controller = c
		v.err = v.configure()
	}))
	defer handler.Close()
	return ext.call(21, v.hwnd, uintptr(unsafe.Pointer(opts)), handler.Ref()) // CreateCoreWebView2ControllerWithOptions
}
func viewSettings(view *webObject) (*webObject, error) {
	settings, err := view.object(3) // get_Settings
	if err != nil {
		return nil, err
	}
	defer settings.release()
	return settings.query("{cb56846c-4168-4d53-b04f-03b6d6796ff2}") // ICoreWebView2Settings4
}
func privateSettings(view *webObject) error {
	settings, err := viewSettings(view)
	if err != nil {
		return err
	}
	defer settings.release()
	// Web messages, script dialogs, status bar, DevTools, context menus,
	// host objects, error pages, browser shortcuts, password save, autofill.
	for _, setter := range []int{6, 8, 10, 12, 14, 16, 20, 24, 26, 28} {
		if err := settings.call(setter, 0); err != nil {
			return err
		}
	}
	return nil
}
func approvedLink(uri string) bool {
	return uri == "https://ccapis.xyz/" || uri == "https://ccapis.xyz/annual-report" || uri == "https://github.com/gaochiyifeng/AI-Token-Report-2026"
}
func followLink(uri string, initiated bool) {
	if !initiated || !approvedLink(uri) {
		return
	}
	// Never pass the local URL, the user's profile or any request data.
	_ = windows.ShellExecute(0, nil, windows.StringToUTF16Ptr(uri), nil, nil, 1)
}
func (v *nativeView) playerRoot() string {
	if h := v.app.viewerHost.Load(); h != nil {
		return "http://" + *h + "/"
	}
	return ""
}
func (v *nativeView) allowResource(uri string) bool {
	if strings.HasPrefix(uri, "http://"+v.app.host+"/") {
		return true
	}
	root := v.playerRoot()
	return root != "" && (strings.HasPrefix(uri, root) || strings.HasPrefix(uri, "blob:"+root))
}
func (v *nativeView) resource(args *webObject) {
	req, err := args.object(3) // get_Request
	if err == nil {
		defer req.release()
		if v.allowResource(req.text(3)) {
			return
		}
	}
	// CreateWebResourceResponse, put_Response. Fail closed even on error.
	var response *webObject
	err = v.env.call(4, 0, 403, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Blocked"))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Content-Length: 0"))), uintptr(unsafe.Pointer(&response)))
	if err == nil && response != nil {
		defer response.release()
		if args.call(5, uintptr(unsafe.Pointer(response))) == nil {
			return
		}
	}
	if req != nil {
		_ = req.call(4, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("about:blank"))))
	}
}
func (v *nativeView) allowExport(uri, media, name string) bool {
	root := v.playerRoot()
	if root == "" || !strings.HasPrefix(uri, "blob:"+root) {
		return false
	}
	format, _, _ := strings.Cut(strings.ToLower(media), ";")
	ext := strings.ToLower(filepath.Ext(name))
	return format == "image/png" && ext == ".png" || format == "video/mp4" && ext == ".mp4" || format == "video/webm" && ext == ".webm"
}
func (v *nativeView) download(args *webObject) {
	operation, err := args.object(3) // get_DownloadOperation
	if err == nil {
		defer operation.release()
		// Allow only the active local player's image/video blob exports.
		if v.allowExport(operation.text(9), operation.text(11), args.text(6)) {
			return
		}
	}
	_ = args.call(5, 1) // put_Cancel
	_ = args.call(9, 1) // put_Handled
}
func (v *nativeView) configure() error {
	view, err := v.controller.object(25) // get_CoreWebView2
	if err != nil {
		return err
	}
	v.view = view
	if err := privateSettings(view); err != nil {
		return err
	}
	if err := view.call(57, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("*"))), 0); err != nil {
		return err
	} // AddWebResourceRequestedFilter
	ext, err := view.query("{20d02d59-6df2-42dc-bd06-f98a694b1302}") // ICoreWebView2_4
	if err != nil {
		return err
	}
	defer ext.release()
	err = errors.Join(
		subscribe[navigationStarted](view, 7, func(a *webObject) {
			uri := a.text(3)
			if uri == v.url {
				return
			}
			_ = a.call(8, 1) // put_Cancel
			followLink(uri, a.flag(4))
		}),
		subscribe[navigationStarted](view, 17, func(a *webObject) { // FrameNavigationStarting
			uri := a.text(3)
			if uri != "about:blank" && (uri == "" || uri != v.playerRoot()) {
				_ = a.call(8, 1)
			}
		}),
		subscribe[newWindowRequested](view, 44, func(a *webObject) {
			_ = a.call(6, 1) // put_Handled
			followLink(a.text(3), a.flag(8))
		}),
		subscribe[permissionRequested](view, 23, func(a *webObject) { _ = a.call(7, 2) }), // put_State(DENY)
		subscribe[downloadStarted](ext, 75, v.download),
		subscribe[resourceRequested](view, 55, v.resource),
		subscribe[navigationFinished](view, 15, func(a *webObject) {
			if v.ready || v.closed {
				return
			}
			if !a.flag(3) {
				v.err = errors.New("WebView2 initial page did not load")
			} else {
				v.ready = true
			}
		}))
	if err != nil {
		return err
	}
	if err := v.controller.call(4, 1); err != nil {
		return err
	} // put_IsVisible
	if err := v.bounds(); err != nil {
		return err
	}
	return view.call(5, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(v.url)))) // Navigate
}
func (v *nativeView) bounds() error {
	var rect windows.Rect
	if ok, _, err := hostUser.NewProc("GetClientRect").Call(v.hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return err
	}
	if rect == v.client || rect.Right <= rect.Left || rect.Bottom <= rect.Top {
		return nil
	}
	if err := v.controller.call(6, uintptr(unsafe.Pointer(&rect))); err != nil {
		return err
	} // put_Bounds
	v.client = rect
	return nil
}
func (v *nativeView) close() {
	v.closed = true
	if v.controller != nil {
		_ = v.controller.call(24)
	} // Close
	for _, obj := range []*webObject{v.view, v.controller, v.env} {
		if obj != nil {
			obj.release()
		}
	}
	windows.CoUninitialize()
}

func (v *nativeView) attach(ctx context.Context, folder string) (func(), func(), error) {
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && !errors.Is(err, windows.Errno(1)) {
		return nil, nil, err
	}
	timeout, end := context.WithTimeout(ctx, 15*time.Second)
	defer end()
	err := webviewloader.CreateCoreWebView2EnvironmentWithOptions(v,
		webviewloader.WithUserDataFolder(folder),
		webviewloader.WithAllowSingleSignOnUsingOSPrimaryAccount(false),
		webviewloader.WithExclusiveUserDataFolderAccess(true),
		webviewloader.WithAdditionalBrowserArguments("--disable-background-networking --disable-sync --no-first-run --disable-extensions"))
	if err == nil {
		host, _ := hostWindows.Load(v.hwnd)
		err = pumpHost(timeout, func() bool { return v.err != nil || v.ready || host.(*hostWindow).closing })
		if err == nil {
			err = v.err
		}
		if err == nil && !v.ready {
			err = errors.New("WebView2 initialization interrupted")
		}
		if err == nil {
			h := host.(*hostWindow)
			h.moved = func() {
				if !v.closed {
					_ = v.controller.call(23) // NotifyParentWindowPositionChanged
				}
			}
			// Let WebView2 stop rendering while minimized, without unloading the report.
			h.visibility = func(visible bool) {
				if !v.closed {
					var value uintptr
					if visible {
						value = 1
					}
					_ = v.controller.call(4, value) // put_IsVisible
				}
			}
		}
	}
	return func() {
		if !v.closed {
			_ = v.bounds()
		}
	}, v.close, err
}

func (a *app) runDesktopWindow(ctx context.Context, address string, visible bool) error {
	if runtime.GOARCH != "amd64" {
		return errors.New("unsupported WebView2 host architecture")
	}
	if _, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil {
		return err
	}
	// Use an app-specific cache directory and an InPrivate controller.
	// Never reuse the interactive Microsoft Edge or Chrome user profile.
	base, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	folder := filepath.Join(base, "Starletter", "2026", "WebView2")
	return runHost(ctx, func(hwnd uintptr) (func(), func(), error) {
		v := &nativeView{hwnd: hwnd, app: a, url: address}
		return v.attach(ctx, folder)
	}, visible)
}
