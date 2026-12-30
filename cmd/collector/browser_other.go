//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

func openBrowser(url string) error {
	if runtime.GOOS == "darwin" {
		if exec.Command("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "--app="+url).Start() == nil {
			return nil
		}
		return exec.Command("/usr/bin/open", url).Run()
	}
	return exec.Command("xdg-open", url).Start()
}
