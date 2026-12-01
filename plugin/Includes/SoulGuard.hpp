// Soul Link : détours du code du jeu (relevés F1 et F3 du Mac, 01/12, X 1.0). Un Pokémon de la liste
// SLGUARD (EC) passe pour K.O. partout où le jeu demande « peut combattre » (il n'est plus envoyé au
// combat), et toute hausse de ses PV est refusée (Centre, soins), sans rien écrire dans la sauvegarde.
#pragma once
#include <3ds.h>

namespace SoulGuard
{
    // Ligne SLGUARD de Coop XY (après le mot) : EC en hexadécimal séparés par des espaces ; vide = aucun.
    // Les détours ne sont posés qu'à la première liste non vide, et seulement si le code du jeu est bien
    // celui relevé (sinon rien n'est touché et c'est écrit dans le journal).
    void SetList(const char *args);
    // Soin refusé depuis le dernier appel : vrai et EC du Pokémon (pour une notification de Coop XY).
    bool TakeRefused(u32 &ec);
    // État pour le journal : 0 pas posés, 1 posés, -1 code du jeu inattendu.
    int State(void);
}
