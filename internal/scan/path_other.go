//go:build !windows

package scan

import "os"

func localVolume(string) bool      { return true }
func isLink(info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
