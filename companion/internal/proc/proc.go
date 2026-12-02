// Package proc lance les programmes externes sans ouvrir de fenêtre d'invite de commandes sous
// Windows, et dit si un programme tourne sans en lancer un autre.
//
// Règle du dépôt (vérifiée par TestNoBareExec) : aucun exec.Command en dehors de ce paquet.
// Sous Windows, coop lancé par la fenêtre Coop XY n'a pas de console : chaque programme console
// qu'il lancerait sans CREATE_NO_WINDOW ferait apparaître une invite de commandes à l'écran.
package proc

import (
	"context"
	"os/exec"
)

// Command est exec.Command, sans invite de commandes sous Windows.
func Command(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	NoConsole(c)
	return c
}

// CommandContext est exec.CommandContext, sans invite de commandes sous Windows.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	NoConsole(c)
	return c
}
