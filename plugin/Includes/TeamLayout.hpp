// TeamLayout : géométrie et navigation de l'écran d'équipe de l'ami, sans dépendance à la 3DS
// (testé sur l'ordinateur, tests/plugin). Même disposition que l'écran Pokémon du jeu : 2 colonnes
// de 3 cartes sur l'écran du bas (320 x 240), emplacement 0 en haut à gauche, 1 en haut à droite...
#pragma once

namespace TeamLayout
{
    struct Rect { int x, y, w, h; };

    constexpr int kCardW = 150, kCardH = 70;

    Rect Card(int slot);                 // carte de l'emplacement 0..5
    int  CardAt(int x, int y);           // emplacement touché au stylet, -1 si aucun
    // Déplacement de la sélection : dx -1/+1 (colonne), dy -1/+1 (ligne). Reste sur place si la
    // case visée n'existe pas (count = nombre de Pokémon de l'équipe).
    int  Move(int sel, int dx, int dy, int count);
    // Couleur de la barre de PV : 0 vert (plus de la moitié), 1 jaune (plus d'un cinquième), 2 rouge.
    int  HpColor(int hp, int hpMax);
    int  HpWidth(int hp, int hpMax, int full); // largeur remplie de la barre
}
