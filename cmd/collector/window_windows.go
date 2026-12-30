package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const hostID = "CCAPIS.Starletter.TokenReport.2026"

// Windows COLORREF values are 0x00BBGGRR. Match the application header.
const (
	hostCaption = 0x00230e11 // #110e23
	hostText    = 0x00fff3f6 // #f6f3ff
	hostBorder  = 0x00502e3a // #3a2e50
)

var (
	hostUser        = windows.NewLazySystemDLL("user32.dll")
	hostDispatch    = hostUser.NewProc("DispatchMessageW")
	hostTranslate   = hostUser.NewProc("TranslateMessage")
	hostGet         = hostUser.NewProc("GetMessageW")
	hostDefault     = hostUser.NewProc("DefWindowProcW")
	hostSend        = hostUser.NewProc("SendMessageW")
	hostPost        = hostUser.NewProc("PostThreadMessageW")
	hostSetPosition = hostUser.NewProc("SetWindowPos")
	hostParameters  = hostUser.NewProc("SystemParametersInfoW")
	hostCopy        = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")
	hostCallback    = windows.NewCallback(hostProc)
	hostWindows     sync.Map // Only handles created here. State lives on the owner thread.
	setHostID       = sync.OnceValue(func() error {
		set := windows.NewLazySystemDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")
		if err := set.Find(); err != nil {
			return err
		}
		hr, _, _ := set.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(hostID))))
		if int32(hr) < 0 {
			return fmt.Errorf("AppUserModelID: %08x", uint32(hr))
		}
		return nil
	})
)

func systemContrast() bool {
	var contrast struct {
		size, flags uint32
		scheme      uintptr // Borrowed scheme name. Only the flags are needed.
	}
	contrast.size = uint32(unsafe.Sizeof(contrast))
	ok, _, _ := hostParameters.Call(0x42, uintptr(contrast.size), uintptr(unsafe.Pointer(&contrast)), 0) // SPI_GETHIGHCONTRAST
	return ok == 0 || contrast.flags&1 != 0
}

// Keep native caption buttons, snap layouts, hit testing and keyboard controls.
// Older Windows releases ignore unsupported colors. Defer to the system palette
// when the user enables a contrast theme, including while the app is open.
func styleHost(hwnd uintptr) {
	const defaultColor = 0xffffffff
	dark, caption, text, border := uint32(1), uint32(hostCaption), uint32(hostText), uint32(hostBorder)
	if systemContrast() {
		dark, caption, text, border = 0, defaultColor, defaultColor, defaultColor
	}
	set := func(attribute, value uint32) error {
		return windows.DwmSetWindowAttribute(windows.HWND(hwnd), attribute, unsafe.Pointer(&value), uint32(unsafe.Sizeof(value)))
	}
	_ = set(windows.DWMWA_USE_IMMERSIVE_DARK_MODE, dark)
	if set(windows.DWMWA_CAPTION_COLOR, caption) == nil {
		_ = set(windows.DWMWA_TEXT_COLOR, text)
		_ = set(windows.DWMWA_BORDER_COLOR, border)
	}
}

type hostClass struct {
	size, style                      uint32
	proc                             uintptr
	classExtra, windowExtra          int32
	module, icon, cursor, background uintptr
	menu, name                       *uint16
	small                            uintptr
}

type hostMessage struct {
	hwnd    uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

type hostWindow struct {
	module             uintptr
	dpi                int32
	icons              map[int32]uintptr
	work               windows.Rect
	resize             func()
	moved              func()
	visibility         func(bool)
	minimized          bool
	closing, destroyed bool
}

func hostMonitor(rect windows.Rect) (windows.Rect, int32, error) {
	monitor, _, _ := hostUser.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&rect)), 2)
	var info struct {
		size         uint32
		bounds, work windows.Rect
		flags        uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := hostUser.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return windows.Rect{}, 0, err
	}
	dpi := int32(96)
	get := windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	if get.Find() == nil {
		var dx, dy int32
		if hr, _, _ := get.Call(monitor, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr == 0 && dx >= 48 && dx <= 960 {
			dpi = dx
		}
	}
	return info.work, dpi, nil
}

func hostBounds(work windows.Rect, dpi int32) windows.Rect {
	width, height := work.Right-work.Left, work.Bottom-work.Top
	margin := 32 * dpi / 96
	w := min(1200*dpi/96, width-min(margin, width/8))
	h := min(840*dpi/96, height-min(margin, height/8))
	x, y := work.Left+(width-w)/2, work.Top+(height-h)/2
	return windows.Rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
}

func (h *hostWindow) icon(size int32) uintptr {
	pixels := (size*h.dpi + 48) / 96
	if h.icons[pixels] == 0 {
		// Load the application's RT_GROUP_ICON resource. No shared system icon.
		icon, _, _ := hostUser.NewProc("LoadImageW").Call(h.module, 1, 1, uintptr(pixels), uintptr(pixels), 0)
		h.icons[pixels] = icon
	}
	return h.icons[pixels]
}

func (h *hostWindow) setIcons(hwnd uintptr) {
	for index, size := range []int32{16, 32} {
		if icon := h.icon(size); icon != 0 {
			hostSend.Call(hwnd, 0x80, uintptr(index), icon) // WM_SETICON
		}
	}
}

func hostProc(hwnd, msg, w, l uintptr) uintptr {
	if value, ok := hostWindows.Load(hwnd); ok {
		h := value.(*hostWindow)
		switch msg {
		case 0x031a, 0x001a: // WM_THEMECHANGED / WM_SETTINGCHANGE
			if !h.closing {
				styleHost(hwnd)
			}
		case 0x10, 2: // WM_CLOSE / WM_DESTROY
			h.closing = true
			if msg == 2 {
				h.destroyed = true
			}
			// Wake a GetMessage that dispatched a synchronous WM_CLOSE.
			hostPost.Call(uintptr(windows.GetCurrentThreadId()), 0, 0, 0)
			return 0
		case 3: // WM_MOVE: a drag does not resize the client area.
			if h.moved != nil && !h.closing && !h.minimized {
				h.moved()
			}
			return 0
		case 5: // WM_SIZE
			if h.closing {
				return 0
			}
			if minimized := w == 1; minimized != h.minimized {
				h.minimized = minimized
				if h.visibility != nil {
					h.visibility(!minimized)
				}
			}
			if h.resize != nil && !h.minimized {
				h.resize()
			}
			return 0
		case 0x24: // WM_GETMINMAXINFO: ptMinTrackSize follows three POINTs.
			if l != 0 {
				minimum := [2]int32{min(560*h.dpi/96, h.work.Right-h.work.Left), min(420*h.dpi/96, h.work.Bottom-h.work.Top)}
				hostCopy.Call(l+24, uintptr(unsafe.Pointer(&minimum)), unsafe.Sizeof(minimum))
			}
			return 0
		case 0x02e0: // WM_DPICHANGED
			dpi := int32(w & 0xffff)
			if l == 0 || dpi < 48 || dpi > 960 {
				return 0
			}
			var rect windows.Rect
			hostCopy.Call(uintptr(unsafe.Pointer(&rect)), l, unsafe.Sizeof(rect))
			if work, _, err := hostMonitor(rect); err == nil {
				h.work = work
			}
			h.dpi = dpi
			h.setIcons(hwnd)
			width := min(rect.Right-rect.Left, h.work.Right-h.work.Left)
			height := min(rect.Bottom-rect.Top, h.work.Bottom-h.work.Top)
			if width > 0 && height > 0 {
				x := min(max(h.work.Left, rect.Left), h.work.Right-width)
				y := min(max(h.work.Top, rect.Top), h.work.Bottom-height)
				hostSetPosition.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x14)
			}
			return 0
		}
	}
	res, _, _ := hostDefault.Call(hwnd, msg, w, l)
	return res
}

// Keep cancellation thread-local. Never send a close to another window,
// even if Windows has already recycled the numeric handle.
func pumpHost(ctx context.Context, done func() bool) error {
	thread := windows.GetCurrentThreadId()
	posted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		hostPost.Call(uintptr(thread), 0, 0, 0)
		close(posted)
	})
	defer func() {
		if !stop() {
			<-posted
		}
	}()
	var msg hostMessage
	for !done() && ctx.Err() == nil {
		ret, _, err := hostGet.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) == -1 {
			return err
		}
		if ret == 0 {
			return nil
		}
		hostTranslate.Call(uintptr(unsafe.Pointer(&msg)))
		hostDispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
	return ctx.Err()
}

// The attach callback, all window messages, COM cleanup and destruction run
// on the same thread. No top-level window becomes visible until attach succeeds.
func runHost(ctx context.Context, attach func(hwnd uintptr) (resize func(), closeView func(), err error), visible bool) error {
	if ctx.Err() != nil {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := setHostID(); err != nil {
		return err
	}
	setDPI := hostUser.NewProc("SetThreadDpiAwarenessContext")
	if setDPI.Find() == nil {
		old, _, _ := setDPI.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
		if old == 0 {
			old, _, _ = setDPI.Call(^uintptr(2))
		}
		if old != 0 {
			defer setDPI.Call(old)
		}
	}
	var module windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module); err != nil {
		return err
	}
	var mouse [2]int32
	hostUser.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&mouse)))
	work, dpi, err := hostMonitor(windows.Rect{Left: mouse[0], Top: mouse[1], Right: mouse[0] + 1, Bottom: mouse[1] + 1})
	if err != nil {
		return err
	}
	box := hostBounds(work, dpi)
	h := &hostWindow{module: uintptr(module), dpi: dpi, work: work, icons: make(map[int32]uintptr)}
	defer func() {
		for _, icon := range h.icons {
			if icon != 0 {
				hostUser.NewProc("DestroyIcon").Call(icon)
			}
		}
	}()
	name := windows.StringToUTF16Ptr(fmt.Sprintf("Starletter.2026.%d", windows.GetCurrentThreadId()))
	class := hostClass{proc: hostCallback, module: h.module, icon: h.icon(32), small: h.icon(16), background: 6, name: name}
	if class.icon == 0 || class.small == 0 {
		return errors.New("application icon missing")
	}
	class.cursor, _, _ = hostUser.NewProc("LoadCursorW").Call(0, 32512)
	class.size = uint32(unsafe.Sizeof(class))
	// Exposed client edges during interactive resizing should not flash white.
	// On successful registration Windows owns and releases the class brush.
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	brush, _, _ := gdi.NewProc("CreateSolidBrush").Call(hostCaption)
	if brush != 0 {
		class.background = brush
	}
	if atom, _, err := hostUser.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		if brush != 0 {
			gdi.NewProc("DeleteObject").Call(brush)
		}
		return err
	}
	defer hostUser.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(name)), h.module)
	title := windows.StringToUTF16Ptr("AI Token Report")
	const appWindow, overlappedClipChildren = 0x40000, 0x02cf0000
	hwnd, _, err := hostUser.NewProc("CreateWindowExW").Call(appWindow, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)),
		overlappedClipChildren, uintptr(box.Left), uintptr(box.Top), uintptr(box.Right-box.Left), uintptr(box.Bottom-box.Top), 0, 0, h.module, 0)
	if hwnd == 0 {
		return err
	}
	hostWindows.Store(hwnd, h)
	defer func() {
		hostWindows.Delete(hwnd)
		if !h.destroyed {
			hostUser.NewProc("DestroyWindow").Call(hwnd)
		}
	}()
	styleHost(hwnd)
	h.setIcons(hwnd)
	resize, closeView, err := attach(hwnd)
	if closeView != nil {
		defer closeView()
	}
	if ctx.Err() != nil || h.closing {
		return nil
	}
	if err != nil {
		return err
	}
	h.resize = resize
	defer func() { h.resize, h.moved, h.visibility = nil, nil, nil }()
	if resize != nil {
		resize()
	}
	if visible {
		hostUser.NewProc("ShowWindow").Call(hwnd, 1)
		hostUser.NewProc("UpdateWindow").Call(hwnd)
	}
	err = pumpHost(ctx, func() bool { return h.closing })
	if ctx.Err() != nil {
		return nil
	}
	return err
}
