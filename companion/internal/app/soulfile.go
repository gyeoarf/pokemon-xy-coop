package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/proto"
	"github.com/gyeoarf/pokemon-xy-coop/companion/internal/soullink"
)

// Fichier d'un Soul Link exporté : tout le run (création, captures, K.O., règles, tirage figé), pour le
// garder et le reprendre plus tard, après avoir joué avec quelqu'un d'autre ou sur un autre ordinateur.
// « resume » est là pour être lu par une personne ; seul « events » sert à la reprise. Un résumé lisible
// est aussi écrit à côté (même nom en .txt), à partager tel quel (choix de l'organisateur, 02/12).
const soulFileFormat = "coop-soullink"

type soulFile struct {
	Format  string            `json:"format"`
	Version int               `json:"version"`
	Name    string            `json:"name"`
	Players map[string]string `json:"players"` // identité -> pseudo
	Resume  string            `json:"resume"`
	Events  []proto.Event     `json:"events"`
}

// maxImport : un import part chez l'hôte en un seul message (limite du serveur 256 Ko).
const maxImport = 200 << 10

// soulExportRun : le run à exporter : celui en cours, sinon le dernier créé.
func soulExportRun(reg *soullink.Registry) *soullink.Run {
	if run := reg.Runs[reg.Last]; run != nil {
		return run
	}
	var last *soullink.Run
	for _, r := range reg.Runs {
		if last == nil || r.Created > last.Created {
			last = r
		}
	}
	return last
}

// soulExport écrit le run dans path (créé ou remplacé).
func (p *Player) soulExport(path string) string {
	if path == "" {
		return "Indiquez le fichier : /soullink exporter <fichier>"
	}
	p.sl.mu.Lock()
	all := p.client.Journal.All()
	reg := soullink.Build(all)
	run := soulExportRun(reg)
	p.sl.mu.Unlock()
	if run == nil {
		return "Aucun Soul Link à exporter."
	}
	f := soulFile{Format: soulFileFormat, Version: 1, Name: run.Name, Players: map[string]string{},
		Resume: run.Summary(p.nameOf), Events: soullink.RunEvents(all, run.ID)}
	for _, pl := range run.Players {
		f.Players[pl] = p.nameOf(pl)
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err == nil {
		if filepath.Ext(path) == "" {
			path += ".json"
		}
		err = os.WriteFile(path, b, 0o644)
	}
	txt := strings.TrimSuffix(path, filepath.Ext(path)) + ".txt"
	if err == nil {
		err = os.WriteFile(txt, []byte(soulReadable(run, p.nameOf)), 0o644)
	}
	if err != nil {
		return "Export impossible : " + err.Error()
	}
	p.Log.Printf("Soul Link « %s » exporté dans %s (résumé : %s)", run.Name, path, txt)
	return "Soul Link exporté : " + filepath.Base(path) + " (à reprendre) et " + filepath.Base(txt) + " (à lire)"
}

// soulImport reprend le run d'un fichier exporté : il redevient le run en cours, pour tous les joueurs
// connectés (les autres le reçoivent à leur retour).
func (p *Player) soulImport(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var f soulFile
	if json.Unmarshal(b, &f) != nil || f.Format != soulFileFormat || len(f.Events) == 0 {
		return "", errors.New("ce fichier n'est pas un Soul Link exporté par Coop X/Y")
	}
	var id string
	var players []string
	for _, ev := range f.Events {
		if ev.Kind == soullink.KindRun {
			var d soullink.RunData
			if json.Unmarshal(ev.Data, &d) == nil {
				id, players = d.Run, d.Players
			}
		}
	}
	if id == "" {
		return "", errors.New("fichier incomplet : la création du run manque")
	}
	me := p.client.Hello.PeerID
	in := false
	var names []string
	for _, pl := range players {
		in = in || pl == me
		if n := f.Players[pl]; n != "" && pl != me {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if !in {
		return "", fmt.Errorf("ce run est celui de %s : vous n'en faites pas partie (ou vous avez changé de dossier Coop X/Y)", joinNames(names))
	}
	p.sl.mu.Lock()
	reg := soullink.Build(p.client.Journal.All())
	d := soullink.ImportData{Run: id}
	if reg.Runs[id] == nil { // ce journal ne l'a plus : le run voyage avec l'import
		d.Events = soullink.RunEvents(f.Events, id)
	}
	if raw, _ := json.Marshal(d); len(raw) > maxImport {
		p.sl.mu.Unlock()
		return "", errors.New("run trop long pour être repris d'un fichier")
	}
	p.mu.Lock()
	for pl, n := range f.Players {
		if p.names[pl] == "" && pl != me {
			p.names[pl] = n // amis absents : leur pseudo pour l'affichage
		}
	}
	p.mu.Unlock()
	p.client.Emit(soullink.KindImport, d)
	p.sl.resumed = true
	p.sl.mu.Unlock()
	p.soulLinkUpdate(false)
	msg := fmt.Sprintf("Soul Link « %s » repris avec %s", f.Name, joinNames(names))
	p.Log.Printf("%s", msg)
	return msg, nil
}

// soulFileCommand : « soullink exporter <fichier> » et « soullink importer <fichier> » (chemin gardé tel
// quel, espaces et majuscules compris). Faux si ce n'en est pas une.
func (p *Player) soulFileCommand(c string) bool {
	low := strings.ToLower(c)
	for _, pre := range []string{"soullink ", "sl "} {
		if !strings.HasPrefix(low, pre) {
			continue
		}
		rest := strings.TrimSpace(c[len(pre):])
		lrest := strings.ToLower(rest)
		switch {
		case strings.HasPrefix(lrest, "exporter"):
			fmt.Println(p.soulExport(strings.TrimSpace(rest[len("exporter"):])))
			return true
		case strings.HasPrefix(lrest, "importer"):
			if p.Guest {
				fmt.Println(hostOnly)
				return true
			}
			msg, err := p.soulImport(strings.TrimSpace(rest[len("importer"):]))
			if err != nil {
				msg = "Import impossible : " + err.Error()
				if p.Window {
					p.Log.Printf("@alerte %s", msg) // bandeau de la fenêtre
				}
			}
			fmt.Println(msg)
			return true
		}
	}
	return false
}

// soulReadable : résumé du run pour une personne (fichier .txt à côté de l'export).
func soulReadable(run *soullink.Run, names func(string) string) string {
	var b strings.Builder
	var ps []string
	for _, pl := range run.Players {
		ps = append(ps, names(pl))
	}
	alive, broken, waiting := 0, 0, 0
	for _, l := range run.Links {
		switch l.State {
		case soullink.Alive:
			alive++
		case soullink.Broken:
			broken++
		default:
			waiting++
		}
	}
	fmt.Fprintf(&b, "Soul Link %s\r\n", run.Name)
	fmt.Fprintf(&b, "Joueurs : %s\r\n", joinNames(ps))
	if o := strings.Trim(run.Options(), " []"); o != "" {
		fmt.Fprintf(&b, "Règles : %s\r\n", o)
	}
	fmt.Fprintf(&b, "Liens : %d vivant(s), %d rompu(s), %d en attente\r\n", alive, broken, waiting)
	if run.Over {
		fmt.Fprintf(&b, "Run terminé : toute l'équipe de %s est K.O.\r\n", names(run.OverWhy))
	}
	b.WriteString("\r\n")
	for _, loc := range run.Locs() {
		l := run.Links[loc]
		state := "vivant"
		switch l.State {
		case soullink.Broken:
			state = "rompu"
			if l.Cause != "" {
				state += " (" + l.Cause + ")"
			}
		case soullink.Waiting:
			state = "en attente"
		}
		fmt.Fprintf(&b, "%s : %s\r\n", soullink.Place(loc), state)
		for _, pl := range run.Players {
			switch m := l.Mons[pl]; {
			case m != nil:
				ko := ""
				if m.Fainted {
					ko = ", K.O."
				}
				fmt.Fprintf(&b, "  %s : %s%s\r\n", names(pl), m.Name, ko)
			case l.Missed[pl]:
				fmt.Fprintf(&b, "  %s : rencontre ratée\r\n", names(pl))
			default:
				fmt.Fprintf(&b, "  %s : -\r\n", names(pl))
			}
		}
	}
	return b.String()
}
