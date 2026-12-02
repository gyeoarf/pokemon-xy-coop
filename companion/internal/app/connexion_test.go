package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/peer"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

// Coupures : un refus n'est pas redit comme une « connexion perdue » ; un hôte injoignable rappelle
// que son lien change s'il a relancé.
func TestLostMessage(t *testing.T) {
	if m := lostMessage(&peer.RejectedError{Reject: proto.Reject{Code: "full", Message: "Partie pleine."}}); m != "" {
		t.Fatalf("refus redit : %q", m)
	}
	if m := lostMessage(errors.New("failed to WebSocket dial: expected handshake response status code 101 but got 530")); !strings.Contains(m, "nouveau") {
		t.Fatalf("lien périmé : %q", m)
	}
	if m := lostMessage(errors.New("l'hôte ne répond plus")); !strings.Contains(m, "Reconnexion") {
		t.Fatalf("coupure muette : %q", m)
	}
}
