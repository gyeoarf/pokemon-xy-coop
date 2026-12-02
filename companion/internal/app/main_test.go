package app

import (
	"io"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/bridge"
)

// Les essais vérifient ce qui part vers le plugin : messages en jeu au niveau « tous » (le défaut,
// « aucun », les envoie à la fenêtre ; voir TestMessageLevel et TestNotesToWindow).
func TestMain(m *testing.M) {
	os.Setenv("COOP_MESSAGES", "tous")
	os.Exit(m.Run())
}

// Au niveau par défaut, les messages vont à la fenêtre (« @note ») et rien au plugin.
func TestNotesToWindow(t *testing.T) {
	t.Setenv("COOP_MESSAGES", "")
	var buf strings.Builder
	p := &Player{Log: log.New(&buf, "", 0), br: &bridge.Bridge{Log: log.New(io.Discard, "", 0)}}
	p.notify("Soul Link : Grenousse capture")
	p.notifyInfo("Lea a rejoint la partie")
	if got := buf.String(); got != "@note Soul Link : Grenousse capture\n@note Lea a rejoint la partie\n" {
		t.Fatalf("journal : %q", got)
	}
}
