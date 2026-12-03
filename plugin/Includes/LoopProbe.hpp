// Crochet de boucle (plan « ami dans le plugin ») : un détour CTRPF sur la fonction appelée à chaque
// tour de la boucle principale du jeu (0x108A88, celle que la porte d'appel de Coop XY rappelle).
//
// Étape 1 (ligne LOOPPROBE, COOP_CROCHET_ESSAI=1) : compte les tours, rien d'autre.
// Étape 3a (ligne PORTE, COOP_PORTE_PLUGIN=1) : en plus, un détour sur l'entrée de la fonction de
// chargement de carte (0x3B880C, relevée au débogueur sur X et Y) compte les chargements, et le plugin
// exécute lui-même les appels de la boîte aux lettres de la porte (0x53BF80, même format) quand la
// porte du compagnon n'est pas posée. Il refuse un appel « si le jeu est libre » (drapeau 3) pendant
// une scène, un menu, un combat, ET pendant les 120 tours (2 s de jeu) qui suivent un changement de
// carte ou le retour de la main au joueur.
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
    //           <porte> <chargements> <tours depuis le dernier changement de carte ou retour de la main> <appels> <refus>
    // état : 1 posé, -1 refusé par CTRPF, -2 adresse du jeu inattendue. porte : 0 non demandée,
    // 1 détour de chargement posé, -1 refusé, -2 code du jeu inattendu en 0x3B880C.
    bool Line(char *out, int size);

    // Étape 3b : appel avec des données fournies par Coop XY (ligne PCALL), copiées dans la mémoire du
    // plugin juste avant l'appel, dans le fil du jeu ; rien n'est écrit dans les données de la carte.
    // PCALL <n°> <drapeau 1|3> <fonction> <r0> <r1> <r2> <r3> <octets hex|-> <décalages|->
    // Les arguments et les mots des données (aux décalages donnés) compris dans [kVirt, kVirt+0x100)
    // désignent les données : remplacés par leur adresse dans le plugin. Faux si un appel attend déjà
    // ou si la ligne est mal formée (réponse immédiate dans out).
    bool QueueCall(const char *args, char *out, int size);
    // Réponse d'un appel fini : PCALLED <n°> <0 fait|4 refusé|9 rejeté> <résultat> <raison>.
    bool TakeCallResult(char *out, int size);
}
