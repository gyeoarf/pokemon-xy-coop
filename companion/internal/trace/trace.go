// Package trace : traces détaillées de coop, pour comprendre un gel après coup.
//
// Deux mémoires circulaires : les événements (lignes du journal, appels au jeu, créations, états
// relevés chaque seconde), aussi écrits dans trace-coop.txt, et les écritures brutes dans la mémoire
// du jeu (trop nombreuses pour un fichier : seulement les dernières, recopiées dans un rapport de gel).
// Sans Open, tout reste en mémoire. Rien ici ne doit jamais bloquer ni faire échouer le jeu.
package trace

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	eventLines = 6000
	writeLines = 3000
	fileMax    = 60 << 20 // au-delà, le fichier repart (l'ancien devient trace-coop-avant.txt)
)

type ring struct {
	lines []string
	next  int
	full  bool
}

func (r *ring) add(s string, max int) {
	if len(r.lines) < max {
		r.lines = append(r.lines, s)
		return
	}
	r.lines[r.next] = s
	r.next = (r.next + 1) % max
	r.full = true
}

func (r *ring) tail() []string {
	if !r.full {
		return append([]string(nil), r.lines...)
	}
	out := append([]string(nil), r.lines[r.next:]...)
	return append(out, r.lines[:r.next]...)
}

var (
	mu      sync.Mutex
	events  ring
	writes  ring
	dir     string
	file    *os.File
	written int64
	off     = os.Getenv("COOP_TRACE") == "0"
)

// Dir : dossier des traces (vide sans Open).
func Dir() string {
	mu.Lock()
	defer mu.Unlock()
	return dir
}

// Open écrit désormais les événements dans d/trace-coop.txt (l'ancien fichier devient
// trace-coop-avant.txt). COOP_TRACE=0 coupe tout.
func Open(d string) error {
	if off {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	dir = d
	return reopen()
}

// reopen (mu tenu).
func reopen() error {
	if file != nil {
		file.Close()
		file = nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, "trace-coop.txt")
	os.Remove(filepath.Join(dir, "trace-coop-avant.txt"))
	os.Rename(p, filepath.Join(dir, "trace-coop-avant.txt"))
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	file, written = f, 0
	return nil
}

func stamp() string { return time.Now().Format("15:04:05.000") }

// Printf note un événement.
func Printf(format string, a ...any) {
	if off {
		return
	}
	line := stamp() + " " + strings.TrimRight(fmt.Sprintf(format, a...), "\n")
	mu.Lock()
	defer mu.Unlock()
	events.add(line, eventLines)
	if file != nil {
		n, _ := file.WriteString(line + "\n")
		written += int64(n)
		if written > fileMax {
			reopen()
		}
	}
}

// Write note une écriture brute dans la mémoire du jeu (16 premiers octets).
func Write(who string, addr uint32, data []byte) {
	if off {
		return
	}
	b := data
	if len(b) > 16 {
		b = b[:16]
	}
	line := fmt.Sprintf("%s %s %08X +%d %s", stamp(), who, addr, len(data), hex.EncodeToString(b))
	mu.Lock()
	writes.add(line, writeLines)
	mu.Unlock()
}

// logWriter : copie des lignes du journal (log.Logger) dans les événements.
type logWriter struct{}

func (logWriter) Write(p []byte) (int, error) {
	for _, l := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		Printf("journal | %s", l)
	}
	return len(p), nil
}

// Log : à mettre en sortie d'un log.Logger (avec io.MultiWriter) pour garder ses lignes.
var Log logWriter

// Report écrit gel-AAAAMMJJ-HHMMSS.txt (titre, état du jeu, puis les dernières traces) et renvoie
// son chemin. Sans Open, le rapport va dans le dossier temporaire.
func Report(title, state string) (string, error) {
	mu.Lock()
	d := dir
	ev, wr := events.tail(), writes.tail()
	mu.Unlock()
	if d == "" {
		d = os.TempDir()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n\n== ÉTAT DU JEU ==\n%s\n\n", title, time.Now().Format("2006-01-02 15:04:05"), state)
	fmt.Fprintf(&b, "== ÉVÉNEMENTS (%d derniers) ==\n%s\n\n", len(ev), strings.Join(ev, "\n"))
	fmt.Fprintf(&b, "== ÉCRITURES DANS LE JEU (%d dernières) ==\n%s\n", len(wr), strings.Join(wr, "\n"))
	p := filepath.Join(d, "gel-"+time.Now().Format("20060102-150405")+".txt")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		return "", err
	}
	Printf("rapport écrit : %s", p)
	return p, nil
}

// Reset (tests) : vide les mémoires et ferme le fichier.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	events, writes = ring{}, ring{}
	if file != nil {
		file.Close()
	}
	file, dir, written = nil, "", 0
}
