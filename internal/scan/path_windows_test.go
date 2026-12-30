package scan

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Windows typically restricts symlink creation to administrators, whereas
// unprivileged users can create a local NTFS directory junction.
func TestRejectWindowsJunction(t *testing.T) {
	home, outside := homeDir(t), homeDir(t)
	fixture(t, outside, "secret.jsonl", claude(at, "outside", "outside", 20))
	fixture(t, home, ".claude/projects/inside.jsonl", claude(at, "inside", "inside", 20))
	link := filepath.Join(home, ".claude", "projects", "junction")
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
		"New-Item -ItemType Junction -Path $env:SCAN_LINK -Target $env:SCAN_TARGET -ErrorAction Stop | Out-Null")
	cmd.Env = append(os.Environ(), "SCAN_LINK="+link, "SCAN_TARGET="+outside)
	if err := cmd.Run(); err != nil {
		t.Skipf("junction creation unavailable: %v", err)
	}
	r := run(t, home, "claude")
	if r.Files != 1 || r.Skipped != 1 || len(r.Events) != 1 {
		t.Fatalf("junction traversal: %+v", r)
	}
	if _, err := Run(link, 2026, []string{"claude"}); err == nil {
		t.Fatal("junction as the home directory must be rejected")
	}
}
