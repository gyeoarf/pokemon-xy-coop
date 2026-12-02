//go:build !windows

package proc

import (
	"os/exec"
	"strings"
)

// NoConsole ne fait rien hors Windows.
func NoConsole(*exec.Cmd) {}

// Running dit si un programme de ce nom est ouvert (pgrep, casse indifférente, « .exe » ignoré).
func Running(image string) bool {
	name := strings.TrimSuffix(strings.ToLower(image), ".exe")
	out, err := exec.Command("pgrep", "-i", "-x", name).Output()
	return err == nil && len(strings.TrimSpace(string(out))) > 0
}
