//go:build !windows

package proc

import (
	"os/exec"
	"strings"
)

// NoConsole ne fait rien hors Windows.
func NoConsole(*exec.Cmd) {}

// Running dit si un programme de ce nom est ouvert (pgrep, casse indifférente, « .exe » ignoré).
func Running(image string) bool { return Count(image) > 0 }

// Count : nombre de programmes de ce nom ouverts (-1 si la liste est illisible).
func Count(image string) int {
	name := strings.TrimSuffix(strings.ToLower(image), ".exe")
	out, err := exec.Command("pgrep", "-i", "-x", name).Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok && e.ExitCode() == 1 {
			return 0 // aucun
		}
		return -1
	}
	return len(strings.Fields(string(out)))
}
