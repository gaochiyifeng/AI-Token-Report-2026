//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// Read AppKit rectangles in points (not Retina backing pixels). No browser
// scripting, Accessibility permission or local report URL is needed here.
const macScreenQuery = `
ObjC.import('AppKit')
function run() {
  const screens = $.NSScreen.screens
  const mouse = $.NSEvent.mouseLocation
  let selected = screens.objectAtIndex(0)
  const first = selected.frame
  for (let i = 0; i < screens.count; ++i) {
    const screen = screens.objectAtIndex(i)
    const frame = screen.frame
    if (mouse.x >= frame.origin.x && mouse.x < frame.origin.x + frame.size.width &&
        mouse.y >= frame.origin.y && mouse.y < frame.origin.y + frame.size.height) {
      selected = screen
      break
    }
  }
  const work = selected.visibleFrame
  return JSON.stringify([
    Math.ceil(work.origin.x - first.origin.x),
    Math.ceil(first.origin.y + first.size.height - work.origin.y - work.size.height),
    Math.floor(work.size.width), Math.floor(work.size.height)
  ])
}`

func macWindowArgs(data []byte) []string {
	var frame []int
	if json.Unmarshal(data, &frame) != nil || len(frame) != 4 {
		return nil
	}
	x, y, w, h := frame[0], frame[1], frame[2], frame[3]
	if w < 320 || h < 240 || w > 100000 || h > 100000 || x < -100000 || x > 100000 || y < -100000 || y > 100000 {
		return nil
	}
	width, height := min(1200, w-32), min(840, h-32)
	return []string{
		fmt.Sprintf("--window-size=%d,%d", width, height),
		fmt.Sprintf("--window-position=%d,%d", x+(w-width)/2, y+(h-height)/2),
	}
}

func macLaunchArgs() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	data, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", macScreenQuery).Output()
	if err != nil {
		return nil
	}
	return macWindowArgs(data)
}

func (a *app) openDesktop(_ context.Context, url string) error {
	if runtime.GOOS == "darwin" {
		const chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
		if info, err := os.Stat(chrome); err == nil && info.Mode().IsRegular() {
			args := append([]string{"--app=" + url}, macLaunchArgs()...)
			if exec.Command(chrome, args...).Start() == nil {
				return nil
			}
		}
		return exec.Command("/usr/bin/open", url).Run()
	}
	return exec.Command("xdg-open", url).Start()
}
