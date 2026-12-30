package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

type winScreen struct {
	bounds, work windows.Rect
	dpi          int32
}

// Chromium's launch coordinates are logical pixels. Preserve the shared edge
// between the primary and the adjacent display even when their scales differ.
func winWindowArgs(primary, target winScreen) []string {
	p, b, w := primary.bounds, target.bounds, target.work
	if primary.dpi <= 0 || target.dpi <= 0 || p.Left != 0 || p.Top != 0 ||
		p.Right <= 0 || p.Bottom <= 0 || b.Left > w.Left || b.Top > w.Top ||
		b.Right < w.Right || b.Bottom < w.Bottom || w.Left >= w.Right || w.Top >= w.Bottom {
		return nil
	}
	dip := func(px int32) int32 { return px * 96 / target.dpi }
	mainDip := func(px int32) int32 { return px * 96 / primary.dpi }
	origin := func(start, end, mainEnd int32) int32 {
		switch {
		case start == 0:
			return 0
		case end == mainEnd:
			return mainDip(mainEnd) - dip(end-start)
		case start > 0:
			return mainDip(start)
		case end <= mainEnd:
			return mainDip(end) - dip(end-start)
		default:
			return dip(start)
		}
	}
	width, height := dip(w.Right-w.Left), dip(w.Bottom-w.Top)
	if width < 320 || height < 240 {
		return nil
	}
	cx, cy := min(1200, width-32), min(840, height-32)
	args := []string{fmt.Sprintf("--window-size=%d,%d", cx, cy)}
	// A non-adjacent screen's logical origin depends on intervening displays.
	// Let the browser choose its position instead of guessing.
	if b != p && !(max(b.Left, p.Left) == min(b.Right, p.Right) && b.Top <= p.Bottom && b.Bottom >= p.Top ||
		max(b.Top, p.Top) == min(b.Bottom, p.Bottom) && b.Left <= p.Right && b.Right >= p.Left) {
		return args
	}
	x := origin(b.Left, b.Right, p.Right) + dip(w.Left-b.Left) + (width-cx)/2
	y := origin(b.Top, b.Bottom, p.Bottom) + dip(w.Top-b.Top) + (height-cy)/2
	return append(args, fmt.Sprintf("--window-position=%d,%d", x, y))
}

func winLaunchArgs() []string {
	user := windows.NewLazySystemDLL("user32.dll")
	setDPI := user.NewProc("SetThreadDpiAwarenessContext")
	getDPI := windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	if setDPI.Find() != nil || getDPI.Find() != nil {
		return nil
	}
	// Read physical work rectangles consistently. Never change the process DPI
	// setting, enumerate browser windows or move an existing native window.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old, _, _ := setDPI.Call(^uintptr(2)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE (-3)
	if old == 0 {
		return nil
	}
	defer setDPI.Call(old)

	at := func(x, y int32) winScreen {
		pixel := windows.Rect{Left: x, Top: y, Right: x + 1, Bottom: y + 1}
		h, _, _ := user.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&pixel)), 2) // nearest
		if h == 0 {
			return winScreen{}
		}
		var info struct {
			size         uint32
			bounds, work windows.Rect
			flags        uint32
		}
		info.size = uint32(unsafe.Sizeof(info))
		if ok, _, _ := user.NewProc("GetMonitorInfoW").Call(h, uintptr(unsafe.Pointer(&info))); ok == 0 {
			return winScreen{}
		}
		var dx, dy int32
		if hr, _, _ := getDPI.Call(h, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr != 0 || dx != dy {
			return winScreen{}
		}
		return winScreen{info.bounds, info.work, dx}
	}
	primary := at(0, 0)
	var mouse struct{ x, y int32 }
	if ok, _, _ := user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&mouse))); ok != 0 {
		if args := winWindowArgs(primary, at(mouse.x, mouse.y)); len(args) > 0 {
			return args
		}
	}
	return winWindowArgs(primary, primary)
}

func (a *app) openDesktop(ctx context.Context, url string) error {
	if err := a.runDesktopWindow(ctx, url, true); err == nil || ctx.Err() != nil {
		a.cancel()
		return nil
	}
	return openBrowser(url)
}

func openBrowser(url string) error {
	args := append([]string{"--app=" + url}, winLaunchArgs()...)
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if !filepath.IsAbs(base) {
			continue
		}
		for _, browser := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			if exec.Command(filepath.Join(base, browser), args...).Start() == nil {
				return nil
			}
		}
	}
	text, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, text, nil, nil, 1)
}
