package scan

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var getDriveType = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW")

func localVolume(home string) bool {
	vol := filepath.VolumeName(home)
	if len(vol) != 2 || vol[1] != ':' {
		return false
	}
	ptr, err := syscall.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false
	}
	kind, _, _ := getDriveType.Call(uintptr(unsafe.Pointer(ptr)))
	return kind == 2 || kind == 3 || kind == 6 // removable, fixed, RAM disk
}

func isLink(info os.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode()&os.ModeSymlink != 0 || (ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0)
}
