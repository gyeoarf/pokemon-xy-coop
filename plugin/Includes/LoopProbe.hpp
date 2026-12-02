// Crochet de boucle (plan « ami dans le plugin ») : un détour CTRPF sur la fonction appelée à chaque
// tour de la boucle principale du jeu (0x108A88, celle que la porte d'appel de Coop XY rappelle).
//
// Étape 1 (ligne LOOPPROBE, COOP_CROCHET_ESSAI=1) : compte les tours, rien d'autre.
// Étape 3a (ligne PORTE, COOP_PORTE_PLUGIN=1) : en plus, un détour sur l'entrée de la fonction de
// chargement de carte (0x3B880C, relevée au débogueur sur X et Y) compte les chargements, et le plugin
// exécute lui-même les appels de la boîte aux lettres de la porte (0x53BF80, même format) quand la
// porte du compagnon n'est pas posée. Il refuse un appel « si le jeu est libre » (drapeau 3) pendant
// une scène, un menu, un combat, ET pendant les tours qui suivent un chargement de carte. Il prête
// aussi sa propre mémoire pour l'entrée de création (plus d'emprunt dans les données de la zone).
#pragma once
#include <3ds.h>

namespace LoopProbe
{
    // Pose le détour de boucle (une fois). Refusé si l'instruction d'origine dépend de PC (CTRPF le dit).
    void Enable(void);
    // Enable, plus le détour de chargement et l'exécution des appels de la boîte (une fois).
    void EnableGate(void);
    // Ligne d'état pour Coop XY (vide tant que rien n'a été demandé) :
    // LOOPPROBE <état> <tours> <tours où la main était retirée> <1re instruction> <2e instruction>
    //           <porte> <chargements> <tours depuis le dernier chargement> <appels> <refus>
    // état : 1 posé, -1 refusé par CTRPF, -2 adresse du jeu inattendue. porte : 0 non demandée,
    // 1 détour de chargement posé, -1 refusé, -2 code du jeu inattendu en 0x3B880C.
    bool Line(char *out, int size);
}
