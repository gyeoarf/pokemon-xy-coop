// MenuLayout : géométrie et navigation du menu A devant l'ami et du panneau de lieu, sans dépendance à
// la 3DS (testé sur l'ordinateur, tests/plugin). Positions de la mise en page du jeu pour le menu d'un
// joueur du PSS (selectmenu_lower.bclyt, lue dans X 1.0 le 30/11) : repère du jeu au centre de l'écran
// du bas, y vers le haut, converti ici en pixels de l'écran (x = 160 + X, y = 120 - Y).
#pragma once

namespace MenuLayout
{
    struct Rect { int x, y, w, h; };

    // Boutons : 0 Équipe, 1 Messages, 2 Emotes (rangée du haut), 3 Échanges, 4 Soul Link (rangée du
    // bas), 5 retour (flèche en bas à droite).
    enum { kTeam, kMessages, kEmotes, kTrade, kSoulLink, kBack, kButtons };
    constexpr int kBase = 50, kIcon = 40;   // socle pss_icon_base, icône
    constexpr int kLabelDy = 35;            // libellé 35 px sous le centre du bouton

    void Center(int button, int &x, int &y); // centre du bouton (pixels de l'écran du bas)
    Rect Hit(int button);                   // zone tactile du bouton (socle et libellé)
    int  ButtonAt(int x, int y);            // bouton touché au stylet, -1 si aucun
    // Déplacement de la sélection à la croix : dx -1/+1, dy -1/+1. Le retour est à droite de Soul Link.
    int  Move(int sel, int dx, int dy);

    constexpr Rect kCard{10, 20, 180, 40};   // fiche de l'ami (wnd1 180 x 40 en (-60, 80))
    constexpr Rect kSide{195, 20, 120, 40};  // fenêtre de droite (wnd1 120 x 40 en (95, 80))
    constexpr Rect kFace{20, 17, 40, 40};    // visage (face1, (-60, 3) dans la fiche)
    constexpr int  kNameX = 65, kNameY = 40; // nom : boîte 100 x 20 en (15, 0) dans la fiche
    constexpr Rect kTitle{0, 64, 320, 22};   // bandeau du titre (320 x 22 en (0, 45))

    // Panneau de lieu (place_name.bclyt) sur l'écran du haut : il descend, reste, puis remonte.
    // Renvoie le décalage vertical (0 = en place, -kBannerH = caché) à t ms de son apparition.
    constexpr int kBannerH = 64, kBannerIn = 250, kBannerStay = 3500, kBannerOut = 250;
    int BannerOffset(unsigned t);
}
