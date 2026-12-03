package proc

import (
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

const createNoWindow = 0x08000000

// NoConsole évite qu'une invite de commandes s'ouvre pour le programme lancé.
func NoConsole(c *exec.Cmd) {
	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.HideWindow = true
	c.SysProcAttr.CreationFlags |= createNoWindow
}

// Running dit si un programme de ce nom (ex. « azahar.exe », casse indifférente) est ouvert.
// Lit la liste des processus par l'API Windows : aucun programme lancé, donc aucune fenêtre.
func Running(image string) bool { return Count(image) > 0 }

// Count : nombre de programmes de ce nom ouverts (-1 si la liste est illisible).
func Count(image string) int {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return -1
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	n := 0
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		if strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), image) {
			n++
		}
	}
	return n
}
