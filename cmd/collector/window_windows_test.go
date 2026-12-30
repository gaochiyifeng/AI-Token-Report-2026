package main

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestHostBounds(t *testing.T) {
	for _, item := range []struct {
		work windows.Rect
		dpi  int32
		want windows.Rect
	}{
		{windows.Rect{Right: 1920, Bottom: 1040}, 96, windows.Rect{Left: 360, Top: 100, Right: 1560, Bottom: 940}},
		{windows.Rect{Right: 1920, Bottom: 1020}, 144, windows.Rect{Left: 60, Top: 24, Right: 1860, Bottom: 996}},
		{windows.Rect{Left: -1600, Top: 32, Bottom: 1000}, 120, windows.Rect{Left: -1550, Top: 52, Right: -50, Bottom: 980}},
	} {
		if got := hostBounds(item.work, item.dpi); got != item.want {
			t.Errorf("bounds: %v, want %v", got, item.want)
		}
	}
}

func checkHostIcon(t *testing.T, hwnd, index uintptr, expected int32) {
	t.Helper()
	icon, _, _ := hostSend.Call(hwnd, 0x7f, index, 0) // WM_GETICON
	var info struct {
		isIcon, x, y uint32
		mask, color  uintptr
	}
	if ok, _, err := hostUser.NewProc("GetIconInfo").Call(icon, uintptr(unsafe.Pointer(&info))); ok == 0 {
		t.Fatal(err)
	}
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	defer gdi.NewProc("DeleteObject").Call(info.mask)
	defer gdi.NewProc("DeleteObject").Call(info.color)
	var bmp struct {
		kind, width, height, stride int32
		planes, bits                uint16
		data                        uintptr
	}
	ok, _, _ := gdi.NewProc("GetObjectW").Call(info.color, unsafe.Sizeof(bmp), uintptr(unsafe.Pointer(&bmp)))
	if info.isIcon == 0 || ok == 0 || bmp.width != expected || bmp.height != expected {
		t.Fatalf("invalid icon %d: %dx%d, expected %d", index, bmp.width, bmp.height, expected)
	}
}

func TestHostHiddenLifecycle(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("Windows application resources target amd64")
	}
	for _, action := range []string{"close", "cancel", "attach-failure"} {
		t.Run(action, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var handle windows.HWND
			var resized, closed int
			failure := errors.New("failed to attach")
			err := runHost(ctx, func(hwnd uintptr) (func(), func(), error) {
				handle = windows.HWND(hwnd)
				var pid uint32
				thread, _ := windows.GetWindowThreadProcessId(handle, &pid)
				if !windows.IsWindow(handle) || windows.IsWindowVisible(handle) || pid != windows.GetCurrentProcessId() || thread != windows.GetCurrentThreadId() {
					t.Fatal("expected an owned, hidden window")
				}
				var id *uint16
				hr, _, _ := windows.NewLazySystemDLL("shell32.dll").NewProc("GetCurrentProcessExplicitAppUserModelID").Call(uintptr(unsafe.Pointer(&id)))
				if hr != 0 || id == nil {
					t.Fatal("missing taskbar app ID")
				}
				defer windows.CoTaskMemFree(unsafe.Pointer(id))
				if windows.UTF16PtrToString(id) != hostID {
					t.Fatal("wrong taskbar app ID")
				}
				suggested := windows.Rect{Left: 10, Top: 10, Right: 1010, Bottom: 710}
				hostSend.Call(hwnd, 0x2e0, 144|(144<<16), uintptr(unsafe.Pointer(&suggested)))
				checkHostIcon(t, hwnd, 0, 24)
				checkHostIcon(t, hwnd, 1, 48)
				var limits [10]int32
				hostSend.Call(hwnd, 0x24, 0, uintptr(unsafe.Pointer(&limits)))
				if limits[6] <= 0 || limits[7] <= 0 {
					t.Fatal("missing window minimum")
				}
				cleanup := func() {
					closed++
					if windows.IsWindowVisible(handle) || !windows.IsWindow(handle) || thread != windows.GetCurrentThreadId() {
						t.Error("invalid cleanup order")
					}
				}
				if action == "attach-failure" {
					return nil, cleanup, failure
				}
				if action == "cancel" {
					time.AfterFunc(45*time.Millisecond, cancel)
				} else {
					hostUser.NewProc("PostMessageW").Call(hwnd, 5, 0, 0)
					hostUser.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0)
				}
				return func() { resized++ }, cleanup, nil
			}, false)
			if action == "attach-failure" && !errors.Is(err, failure) || action != "attach-failure" && err != nil {
				t.Fatalf("%s: %v", action, err)
			}
			if closed != 1 || windows.IsWindow(handle) || action == "close" && resized < 2 || ctx.Err() == context.DeadlineExceeded {
				t.Fatalf("closed %d, resized %d, context %v", closed, resized, ctx.Err())
			}
		})
	}
}
