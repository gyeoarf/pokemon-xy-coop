package romread

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// État de chiffrement d'un dump, pour expliquer pourquoi Azahar refuse un jeu.
//
// Azahar ne lance que les jeux déchiffrés ET marqués comme tels : drapeau NoCrypto (bit 0x04 de
// l'octet +0x18F de l'en-tête NCCH, soit 0x418F dans un .3ds habituel). Certains outils de dump
// déchiffrent le contenu sans poser ce drapeau : Azahar affiche alors « Application chiffrée non
// supportée ». Vu le 30/11 avec le jeu d'un ami ; corrigé en mettant cet octet à 04 sur une copie.
type Crypto struct {
	FlagOffset int64 // position de l'octet des drapeaux dans le fichier
	Flags      byte  // valeur actuelle de cet octet
	NoCrypto   bool  // drapeau posé
	Decrypted  bool  // contenu lisible en clair (RomFS reconnue)
	ProgramID  uint64
}

// IsPokemonXY dit si c'est Pokémon X ou Y (identifiants des versions européennes et américaines).
func (c Crypto) IsPokemonXY() bool {
	return c.ProgramID == 0x0004000000055D00 || c.ProgramID == 0x0004000000055E00
}

const ncchFlags7 = 0x18F

// Inspect lit l'état de chiffrement d'un .3ds/.cci (NCSD) ou .cxi (NCCH).
func Inspect(path string) (Crypto, error) {
	var c Crypto
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	h := make([]byte, 0x100)
	if _, err := f.ReadAt(h, 0x100); err != nil {
		return c, errors.New("ce fichier n'est pas un jeu 3DS (.3ds, .cci ou .cxi)")
	}
	first := make([]byte, 4)
	if _, err := f.ReadAt(first, 0); err == nil && binary.LittleEndian.Uint32(first) == 0x2020 {
		return c, errors.New("c'est un fichier d'installation .cia, que coop ne sait pas lire : il faut le jeu en .3ds ou .cxi (dump déchiffré de la cartouche, par exemple avec GodMode9)")
	}
	var ncch int64
	switch string(h[:4]) {
	case "NCSD":
		ncch = int64(binary.LittleEndian.Uint32(h[0x20:])) * 0x200
	case "NCCH":
	default:
		return c, errors.New("ce fichier n'est pas un jeu 3DS (.3ds, .cci ou .cxi)")
	}
	nh := make([]byte, 0x100)
	if _, err := f.ReadAt(nh, ncch+0x100); err != nil || string(nh[:4]) != "NCCH" {
		return c, errors.New("partition du jeu introuvable")
	}
	c.ProgramID = binary.LittleEndian.Uint64(nh[0x18:])
	c.FlagOffset = ncch + ncchFlags7
	c.Flags = nh[ncchFlags7-0x100]
	c.NoCrypto = c.Flags&0x04 != 0
	if r, err := Open(path); err == nil {
		r.Close()
		c.Decrypted = true
	}
	return c, nil
}

// Problem renvoie une explication en clair si Azahar va refuser ce jeu, sinon "".
func (c Crypto) Problem() string {
	switch {
	case !c.Decrypted:
		return "ce jeu est chiffré : Azahar ne peut pas le lancer. Refaites le dump de votre cartouche en version déchiffrée (par exemple avec GodMode9 : « Decrypt file »)."
	case !c.NoCrypto:
		return "ce jeu est bien déchiffré mais marqué « chiffré » : Azahar affichera « Application chiffrée non supportée ». coop peut en écrire une copie corrigée à côté (seul le marquage change)."
	}
	return ""
}

// FixedName propose le nom de la copie corrigée : « Pokemon Y.3ds » → « Pokemon Y (coop).3ds ».
func FixedName(path string) string {
	ext := ""
	if i := strings.LastIndex(path, "."); i > strings.LastIndexAny(path, `/\`) {
		ext = path[i:]
		path = path[:i]
	}
	return path + " (coop)" + ext
}

// WriteFixedCopy écrit dans dst une copie de src avec le drapeau NoCrypto posé. src n'est jamais modifié.
// Refuse si le contenu n'est pas déchiffré (poser le drapeau ne servirait à rien) ou si dst existe.
func WriteFixedCopy(src, dst string, progress func(done, total int64)) error {
	c, err := Inspect(src)
	if err != nil {
		return err
	}
	if !c.Decrypted {
		return errors.New("contenu chiffré : il faut refaire le dump, une copie corrigée ne suffirait pas")
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			os.Remove(dst)
		}
	}()
	buf := make([]byte, 4<<20)
	var done int64
	for {
		n, err := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return fmt.Errorf("écriture de la copie : %w", werr)
			}
			done += int64(n)
			if progress != nil {
				progress(done, st.Size())
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	// Drapeau NoCrypto posé, clé fixe retirée : la valeur 04 vérifiée à la main le 30/11.
	if _, err := out.WriteAt([]byte{(c.Flags | 0x04) &^ 0x01}, c.FlagOffset); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if c2, err := Inspect(dst); err != nil || !c2.NoCrypto || !c2.Decrypted {
		return errors.New("la copie écrite ne se relit pas correctement")
	}
	ok = true
	return nil
}
