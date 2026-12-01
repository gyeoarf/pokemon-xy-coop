package app

import (
	"encoding/base64"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/soullink"
)

func TestImageLines(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 15))
	img.SetNRGBA(19, 14, color.NRGBA{1, 2, 3, 4})
	lines := imageLines("icon:25", img)
	if lines[0] != "IMG icon:25 20 15" || lines[len(lines)-1] != "IMGE icon:25" {
		t.Fatalf("début/fin : %q %q", lines[0], lines[len(lines)-1])
	}
	var b64 strings.Builder
	for _, l := range lines[1 : len(lines)-1] {
		if len(l) > 1000 {
			t.Fatalf("ligne trop longue pour le plugin : %d", len(l))
		}
		b64.WriteString(strings.TrimPrefix(l, "IMGD icon:25 "))
	}
	raw, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil || len(raw) != 20*15*4 {
		t.Fatalf("%d octets, %v", len(raw), err)
	}
	if got := raw[len(raw)-4:]; got[0] != 1 || got[3] != 4 {
		t.Fatalf("dernier pixel : %v", got)
	}
}

func TestTextKeyLong(t *testing.T) {
	short := textKey("Lea", 19, 0)
	if short != "txt:19:0:4c6561" {
		t.Fatalf("clé courte : %s", short)
	}
	long := textKey("Un nom de lieu vraiment très très long", 15, 0)
	if len(long) > 60 || long == textKey("Un autre nom de lieu vraiment très long", 15, 0) {
		t.Fatalf("clé longue : %s", long)
	}
}

func TestWrapNote(t *testing.T) {
	px := func(s string) int { return 7 * len([]rune(s)) } // police simulée : 7 px par caractère
	if got := wrapNote("Bonjour", px); len(got) != 1 {
		t.Fatalf("court : %q", got)
	}
	two := "Soul Link : Feunnec épargné, c'est votre dernier Pokémon valide" // 63 car. = 441 px
	got := wrapNote(two, px)
	if len(got) != 2 || strings.Join(got, " ") != two {
		t.Fatalf("deux lignes : %q", got)
	}
	if d := len([]rune(got[0])) - len([]rune(got[1])); d > 12 || d < -12 {
		t.Fatalf("lignes déséquilibrées : %q", got)
	}
	three := "Soul Link : toute l'equipe de Lea est K.O., fin du run (/soullink continuer pour poursuivre)"
	got = wrapNote(three, px)
	if len(got) != 3 || strings.Join(got, " ") != three {
		t.Fatalf("trois lignes : %q", got)
	}
	for _, l := range got {
		if px(l) > noteWidth {
			t.Fatalf("ligne trop large : %q", l)
		}
	}
	if got := wrapNote(strings.Repeat("mot ", 60), px); len(got) != 1 {
		t.Fatal("trop long pour trois lignes : texte laissé entier (notification simple)")
	}
}

func TestPausedOldRun(t *testing.T) {
	p := &Player{Window: true, started: time.Now()}
	old := &soullink.Run{ID: "r", Created: time.Now().Add(-time.Hour).UnixMilli()}
	fresh := &soullink.Run{ID: "s", Created: time.Now().Add(time.Second).UnixMilli()}
	if !p.paused(old) || p.paused(fresh) {
		t.Fatal("un run d'avant le lancement attend d'être repris, pas un run neuf")
	}
	p.sl.resumed = true
	if p.paused(old) {
		t.Fatal("repris")
	}
	if (&Player{started: time.Now()}).paused(old) {
		t.Fatal("sans la fenêtre, pas de pause (terminal)")
	}
}
