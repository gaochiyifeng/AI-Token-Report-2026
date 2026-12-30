package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

func openBrowser(url string) error {
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if !filepath.IsAbs(base) {
			continue
		}
		for _, browser := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			if exec.Command(filepath.Join(base, browser), "--app="+url).Start() == nil {
				return nil
			}
		}
	}
	shell := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	text, err := syscall.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	result, _, _ := shell.Call(0, 0, uintptr(unsafe.Pointer(text)), 0, 0, 1)
	if result <= 32 {
		return syscall.EINVAL
	}
	return nil
}
