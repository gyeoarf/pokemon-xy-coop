// TeamLayout : géométrie et navigation de l'écran d'équipe de l'ami, sans dépendance à la 3DS
// (testé sur l'ordinateur, tests/plugin). Positions de la mise en page du jeu (pokelist_lower.bclyt,
// lue dans X 1.0 le 30/11) : 2 colonnes de 3 cartes 160 x 60 sur l'écran du bas (320 x 240),
// emplacement 0 en haut à gauche, 1 en haut à droite (colonne de droite 10 px plus bas).
#pragma once

namespace TeamLayout
{
    struct Rect { int x, y, w, h; };

    constexpr int kCardW = 160, kCardH = 60;

    Rect Card(int slot);                 // carte de l'emplacement 0..5
    Rect Base(int slot);                 // socle vert sous la carte (160 x 64)
    int  CardAt(int x, int y);           // emplacement touché au stylet, -1 si aucun
    // Déplacement de la sélection : dx -1/+1 (colonne), dy -1/+1 (ligne). Reste sur place si la
    // case visée n'existe pas (count = nombre de Pokémon de l'équipe).
    int  Move(int sel, int dx, int dy, int count);
    // Couleur de la barre de PV : 0 vert (plus de la moitié), 1 jaune (plus d'un cinquième), 2 rouge.
    int  HpColor(int hp, int hpMax);
    int  HpWidth(int hp, int hpMax, int full); // largeur remplie de la barre
}
