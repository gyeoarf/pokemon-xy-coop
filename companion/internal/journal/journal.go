// Package journal : journal d'événements fiables, copié chez chaque joueur.
//
// C'est la base du futur registre Soul Link sans serveur central : chaque événement a un
// identifiant unique (Origin, N). Un joueur peut jouer seul, crasher ou se déconnecter :
// à la reconnexion, chacun envoie le vecteur « dernier N connu par émetteur » et l'autre
// renvoie ce qui manque. Fusion idempotente (un doublon est ignoré).
package journal

import (
	"bufio"
	"encoding/json"
	"os"
	"sort"
	"sync"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
)

type Journal struct {
	mu     sync.Mutex
	events map[string]map[uint64]proto.Event
	path   string // fichier JSON Lines, vide = en mémoire seulement
	file   *os.File
}

// Open charge le journal depuis path (créé si absent). path vide = mémoire seule.
func Open(path string) (*Journal, error) {
	j := &Journal{events: map[string]map[uint64]proto.Event{}, path: path}
	if path == "" {
		return j, nil
	}
	if f, err := os.Open(path); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			var ev proto.Event
			if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.Origin != "" {
				j.put(ev)
			}
		}
		f.Close()
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	j.file = f
	return j, nil
}

func (j *Journal) put(ev proto.Event) bool {
	m := j.events[ev.Origin]
	if m == nil {
		m = map[uint64]proto.Event{}
		j.events[ev.Origin] = m
	}
	if _, dup := m[ev.N]; dup {
		return false
	}
	m[ev.N] = ev
	return true
}

// Add ajoute un événement ; renvoie false si on l'avait déjà.
func (j *Journal) Add(ev proto.Event) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.put(ev) {
		return false
	}
	if j.file != nil {
		b, _ := json.Marshal(ev)
		j.file.Write(append(b, '\n'))
		j.file.Sync() // un crash ne doit pas perdre un événement validé
	}
	return true
}

// Next renvoie le prochain numéro libre pour un émetteur.
func (j *Journal) Next(origin string) uint64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	var max uint64
	for n := range j.events[origin] {
		if n > max {
			max = n
		}
	}
	return max + 1
}

// Known : pour chaque émetteur, le plus grand N tel que 1..N sont tous présents.
func (j *Journal) Known() map[string]uint64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := map[string]uint64{}
	for origin, m := range j.events {
		var n uint64
		for {
			if _, ok := m[n+1]; !ok {
				break
			}
			n++
		}
		out[origin] = n
	}
	return out
}

// Missing : événements que l'autre n'a pas, d'après son vecteur known, triés.
func (j *Journal) Missing(known map[string]uint64) []proto.Event {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []proto.Event
	for origin, m := range j.events {
		for n, ev := range m {
			if n > known[origin] {
				out = append(out, ev)
			}
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Origin != out[b].Origin {
			return out[a].Origin < out[b].Origin
		}
		return out[a].N < out[b].N
	})
	return out
}

func (j *Journal) Len() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	n := 0
	for _, m := range j.events {
		n += len(m)
	}
	return n
}

func (j *Journal) Close() error {
	if j.file != nil {
		return j.file.Close()
	}
	return nil
}

// All renvoie une copie de tous les événements (ordre quelconque).
func (j *Journal) All() []proto.Event {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []proto.Event
	for _, m := range j.events {
		for _, ev := range m {
			out = append(out, ev)
		}
	}
	return out
}
