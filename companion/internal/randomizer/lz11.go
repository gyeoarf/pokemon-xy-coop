package randomizer

// CompressLZ11 : vraie compression LZ11 (format des fichiers Nintendo), avec un découpage optimal en
// répétitions et octets littéraux. Le 30/11, une version sans répétitions (fichier plus gros que
// l'original, et même que les données décompressées) figeait le jeu à l'entrée de la forêt de
// Neuvartault : les fichiers doivent rester d'une taille proche de ceux du jeu.
func CompressLZ11(d []byte) []byte {
	n := len(d)
	out := make([]byte, 0, 8+n/2)
	if n > 0 && n < 1<<24 {
		out = append(out, 0x11, byte(n), byte(n>>8), byte(n>>16))
	} else {
		out = append(out, 0x11, 0, 0, 0)
		out = le.AppendUint32(out, uint32(n))
	}
	const (
		window   = 0x1000
		maxLen   = 0x10110 // 65808
		maxChain = 512
	)
	// Plus longue répétition possible à chaque position (chaînes de hachage sur 3 octets).
	bestLen := make([]int, n)
	bestDist := make([]int, n)
	head := make(map[uint32]int)
	prev := make([]int, n)
	for i := 0; i < n; i++ {
		prev[i] = -1
		if i+3 > n {
			continue
		}
		h := uint32(d[i]) | uint32(d[i+1])<<8 | uint32(d[i+2])<<16
		limit := min(maxLen, n-i)
		chain := 0
		if i > 0 && bestLen[i-1] > 0x112 {
			// Suite d'une longue répétition : la même distance donne la longueur précédente moins un.
			bestLen[i], bestDist[i] = bestLen[i-1]-1, bestDist[i-1]
			chain = maxChain
		}
		for j, ok := head[h]; ok && j >= 0 && i-j <= window && chain < maxChain; j, chain = prev[j], chain+1 {
			l := 0
			for l < limit && d[j+l] == d[i+l] {
				l++
			}
			if l > bestLen[i] {
				bestLen[i], bestDist[i] = l, i-j
				if l == limit {
					break
				}
			}
		}
		if j, ok := head[h]; ok {
			prev[i] = j
		}
		head[h] = i
	}
	// Découpage optimal (en bits : drapeau compris), de la fin vers le début.
	tokBits := func(l int) int {
		switch {
		case l <= 0x10:
			return 17
		case l <= 0x110:
			return 25
		}
		return 33
	}
	cost := make([]int, n+1)
	choice := make([]int, n) // 0 = littéral, sinon longueur
	for i := n - 1; i >= 0; i-- {
		cost[i], choice[i] = cost[i+1]+9, 0
		for _, l := range lengthsToTry(bestLen[i]) {
			if c := tokBits(l) + cost[i+l]; c < cost[i] {
				cost[i], choice[i] = c, l
			}
		}
	}
	for i := 0; i < n; {
		flagPos := len(out)
		out = append(out, 0)
		for bit := 7; bit >= 0 && i < n; bit-- {
			l := choice[i]
			if l == 0 {
				out = append(out, d[i])
				i++
				continue
			}
			out[flagPos] |= 1 << bit
			disp := bestDist[i] - 1
			switch {
			case l <= 0x10:
				out = append(out, byte((l-1)<<4|disp>>8), byte(disp))
			case l <= 0x110:
				m := l - 0x11
				out = append(out, byte(m>>4), byte((m&0xF)<<4|disp>>8), byte(disp))
			default:
				m := l - 0x111
				out = append(out, byte(1<<4|m>>12), byte(m>>4), byte((m&0xF)<<4|disp>>8), byte(disp))
			}
			i += l
		}
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out
}

// lengthsToTry : longueurs essayées pour une répétition de longueur max m (toute longueur plus courte
// est possible à la même distance) : toutes jusqu'à 0x111, puis la plus longue.
func lengthsToTry(m int) []int {
	if m < 3 {
		return nil
	}
	r := make([]int, 0, min(m, 0x111))
	for l := 3; l <= min(m, 0x111); l++ {
		r = append(r, l)
	}
	if m > 0x111 {
		r = append(r, m)
	}
	return r
}
