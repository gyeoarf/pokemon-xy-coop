// Essai du crochet de boucle (étape 1 du plan « ami dans le plugin ») : un détour CTRPF sur la fonction
// appelée à chaque tour de la boucle principale du jeu (0x108A88, celle que la porte d'appel de Coop XY
// rappelle). Il compte les tours et lit l'état du jeu depuis le fil du jeu, rien d'autre. Posé seulement
// sur demande de Coop XY (ligne LOOPPROBE, variable COOP_CROCHET_ESSAI=1).
#pragma once
#include <3ds.h>

namespace LoopProbe
{
    // Pose le détour (une fois). Refusé si l'instruction d'origine dépend de PC (CTRPF le dit).
    void Enable(void);
    // Ligne d'état pour Coop XY (vide tant que rien n'a été demandé) :
    // LOOPPROBE <état> <tours> <tours où la main était retirée> <1re instruction> <2e instruction>
    // état : 1 posé, -1 refusé par CTRPF, -2 adresse du jeu inattendue.
    bool Line(char *out, int size);
}
