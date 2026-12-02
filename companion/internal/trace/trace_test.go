package trace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportKeepsLastLines(t *testing.T) {
	Reset()
	defer Reset()
	d := t.TempDir()
	if err := Open(d); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < eventLines+10; i++ {
		Printf("événement %d", i)
	}
	for i := 0; i < writeLines+5; i++ {
		Write("ami 1", 0x08D01E00, []byte{1, 2, 3})
	}
	Write("ami 1", 0x0053BF80, make([]byte, 40))
	p, err := Report("Le jeu est figé", "zone 42")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"Le jeu est figé", "zone 42", "événement 10\n", "événement 6009", "ami 1 0053BF80 +40 " + strings.Repeat("00", 16)} {
		if !strings.Contains(s, want) {
			t.Errorf("rapport sans %q", want)
		}
	}
	if strings.Contains(s, "événement 9\n") {
		t.Error("les plus anciens événements devraient être sortis de la mémoire")
	}
	f, _ := os.ReadFile(filepath.Join(d, "trace-coop.txt"))
	if !strings.Contains(string(f), "événement 0\n") || !strings.Contains(string(f), "rapport écrit") {
		t.Error("trace-coop.txt incomplet")
	}
	// Nouveau lancement : l'ancien fichier est gardé à côté.
	if err := Open(d); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "trace-coop-avant.txt")); err != nil {
		t.Error("trace-coop-avant.txt absent")
	}
}

func TestLogWriterSplitsLines(t *testing.T) {
	Reset()
	defer Reset()
	Log.Write([]byte("12:00:00 [jeu] a\n12:00:01 [jeu] b\n"))
	mu.Lock()
	ev := events.tail()
	mu.Unlock()
	if len(ev) != 2 || !strings.HasSuffix(ev[1], "journal | 12:00:01 [jeu] b") {
		t.Fatalf("lignes : %q", ev)
	}
}
