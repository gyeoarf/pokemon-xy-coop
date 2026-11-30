package azrpc

import (
	"encoding/binary"
	"errors"
	"math"
)

// Vitesse du jeu et vitesse d'animation du fantôme (relevés du 30/11 sur X 1.0 et Azahar 2127.0.1).
//
// La vitesse d'émulation vient de la requête RPC GetPerfStats (type 7, 8 octets de données : u32
// remise à zéro = 0, u32 0). Réponse : une suite de doubles, system_fps, game_fps, time_vblank_interval,
// time_hle_svc, time_hle_ipc, time_gpu, time_swap, time_remaining, emulation_speed, artic_transmitted,
// artic_events. emulation_speed vaut 1,00 à 100 % et 2,00 à 200 % [V, mesuré].
//
// La vitesse de lecture de l'animation d'un personnage est un float à acteur + 0x1E0 (1.0 par défaut) :
// à 2.0 les pas vont deux fois plus vite sans changer le déplacement, et la valeur tient à travers les
// changements d'animation [V, vérifié en jeu].
const (
	tPerfStats       = 7
	perfSpeedIndex   = 8
	actorAnimSpeed   = 0x1E0
	slotActorPointer = 0x97C
)

// EmulationSpeed renvoie la vitesse du jeu (1 = 100 %), mesurée par Azahar.
func (c *Client) EmulationSpeed() (float64, error) {
	out, err := c.request(tPerfStats, make([]byte, 8))
	if err != nil {
		return 0, err
	}
	if len(out) < 8*(perfSpeedIndex+1) {
		return 0, errors.New("statistiques d'Azahar incomplètes")
	}
	v := math.Float64frombits(binary.LittleEndian.Uint64(out[8*perfSpeedIndex:]))
	if math.IsNaN(v) || v <= 0 || v > 100 {
		return 0, errors.New("vitesse d'émulation illisible")
	}
	return v, nil
}

// SetAnimSpeed règle la vitesse de lecture de l'animation du personnage de l'emplacement s.
func (c *Client) SetAnimSpeed(s Slot, v float32) error {
	p, err := c.Read(s.Addr+slotActorPointer, 4)
	if err != nil {
		return err
	}
	act := binary.LittleEndian.Uint32(p)
	if act < heapLo || act >= heapHi {
		return errors.New("personnage absent")
	}
	b := make([]byte, 4)
	putF(b, v)
	return c.Write(act+actorAnimSpeed, b)
}

// AnimSpeedFor : vitesse d'animation à donner au fantôme pour que ses pas suivent le jeu de l'ami
// (vitesse de l'ami / vitesse locale), arrondie au vingtième et bornée à [0,25 ; 4]. Une vitesse
// inconnue (0) compte pour 1.
func AnimSpeedFor(friend, local float64) float32 {
	if friend <= 0 {
		friend = 1
	}
	if local <= 0 {
		local = 1
	}
	r := friend / local
	r = math.Round(r*20) / 20
	return float32(math.Max(0.25, math.Min(4, r)))
}
