package main

import (
	"runtime"
	"slices"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWinWindowArgs(t *testing.T) {
	screen := func(x, y, w, h, dpi int32) winScreen {
		r := windows.Rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
		return winScreen{r, r, dpi}
	}
	p := screen(0, 0, 1920, 1080, 96)
	p.work.Bottom -= 40
	hi := screen(0, 0, 3840, 2160, 192)
	hi.work.Bottom -= 80
	laptop := screen(0, 0, 1920, 1080, 144)
	laptop.work.Bottom -= 60
	left := screen(-1600, 0, 1600, 1000, 120)
	left.work.Left += 60
	right := screen(3840, 0, 1280, 800, 96)
	right.work.Top += 40
	above := screen(0, -1800, 2880, 1800, 192)
	for _, test := range []struct {
		name             string
		primary, current winScreen
		want             []string
	}{
		{"taskbar", p, p, []string{"--window-size=1200,840", "--window-position=360,100"}},
		{"retina", hi, hi, []string{"--window-size=1200,840", "--window-position=360,100"}},
		{"small150", laptop, laptop, []string{"--window-size=1200,648", "--window-position=40,16"}},
		{"left125", p, left, []string{"--window-size=1200,768", "--window-position=-1216,16"}},
		{"right100", hi, right, []string{"--window-size=1200,728", "--window-position=1960,56"}},
		{"above200", p, above, []string{"--window-size=1200,840", "--window-position=120,-870"}},
		{"nonadjacent", p, right, []string{"--window-size=1200,728"}},
		{"invalid", p, winScreen{}, nil},
	} {
		if got := winWindowArgs(test.primary, test.current); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}

func TestWinLaunchRestoresDPI(t *testing.T) {
	get := windows.NewLazySystemDLL("user32.dll").NewProc("GetThreadDpiAwarenessContext")
	if get.Find() != nil {
		t.Skip("DPI context unavailable")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before, _, _ := get.Call()
	args := winLaunchArgs()
	after, _, _ := get.Call()
	if before != after {
		t.Fatal("launch changed the calling thread DPI context")
	}
	t.Logf("query only, no browser opened: %v", args)
}
