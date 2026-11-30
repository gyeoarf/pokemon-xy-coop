package main

import (
	"os/exec"
	"syscall"
)

// hideWindow : pas de fenêtre de console pour coop lancé en arrière-plan.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
