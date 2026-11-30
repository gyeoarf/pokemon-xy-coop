package azsetup

import (
	"os"
	"strconv"
	"strings"
)

// Lecture et retouche minimale d'un fichier INI de QSettings : les lignes sont gardées telles quelles,
// seules les clés modifiées changent.
type iniFile struct {
	lines []string
}

func readIni(path string) (*iniFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseIni(string(b)), nil
}

func parseIni(s string) *iniFile {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return &iniFile{}
	}
	return &iniFile{lines: strings.Split(s, "\n")}
}

func (f *iniFile) String() string { return strings.Join(f.lines, "\n") + "\n" }

func sectionOf(line string) (string, bool) {
	l := strings.TrimSpace(line)
	if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
		return l[1 : len(l)-1], true
	}
	return "", false
}

// find renvoie l'indice de la ligne de la clé (-1 si absente) et la fin de la section (-1 si absente).
func (f *iniFile) find(section, key string) (int, int) {
	in, end := false, -1
	for i, l := range f.lines {
		if s, ok := sectionOf(l); ok {
			if in {
				return -1, end
			}
			in = s == section
			if in {
				end = i + 1
			}
			continue
		}
		if !in {
			continue
		}
		if strings.TrimSpace(l) != "" {
			end = i + 1
		}
		if k, _, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == key {
			return i, end
		}
	}
	return -1, end
}

func (f *iniFile) get(section, key string) string {
	i, _ := f.find(section, key)
	if i < 0 {
		return ""
	}
	_, v, _ := strings.Cut(f.lines[i], "=")
	return strings.TrimSpace(v)
}

func (f *iniFile) set(section, key, value string) {
	i, end := f.find(section, key)
	line := key + "=" + value
	switch {
	case i >= 0:
		f.lines[i] = line
	case end >= 0:
		f.lines = append(f.lines[:end], append([]string{line}, f.lines[end:]...)...)
	default:
		if len(f.lines) > 0 && strings.TrimSpace(f.lines[len(f.lines)-1]) != "" {
			f.lines = append(f.lines, "")
		}
		f.lines = append(f.lines, "["+section+"]", line)
	}
}

// qtList découpe une liste de chaînes écrite par QSettings : éléments séparés par des virgules,
// entre guillemets s'ils en contiennent, barres obliques inverses doublées, \xHHHH pour certains caractères.
func qtList(v string) []string {
	if v == "" || v == "@Invalid()" {
		return nil
	}
	var out []string
	var cur strings.Builder
	quoted := false
	for i := 0; i < len(v); i++ {
		ch := v[i]
		switch {
		case ch == '"':
			quoted = !quoted
		case ch == '\\' && i+1 < len(v):
			i++
			switch v[i] {
			case 'x':
				j := i + 1
				for j < len(v) && j < i+5 && strings.ContainsRune("0123456789abcdefABCDEF", rune(v[j])) {
					j++
				}
				if n, err := strconv.ParseUint(v[i+1:j], 16, 32); err == nil {
					cur.WriteRune(rune(n))
				}
				i = j - 1
			case 'n':
				cur.WriteByte('\n')
			case 't':
				cur.WriteByte('\t')
			default:
				cur.WriteByte(v[i])
			}
		case ch == ',' && !quoted:
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(ch)
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}
