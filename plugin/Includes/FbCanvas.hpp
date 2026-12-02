// FbCanvas : copie locale d'un rectangle de l'image d'un écran de la 3DS, pour dessiner sans toucher
// l'écran pixel par pixel. C++ pur (testé sur l'ordinateur), sans CTRPluginFramework.
//
// Pourquoi : dans Azahar, chaque lecture ou écriture du plugin dans l'image de l'écran passe par un
// chemin lent de l'émulateur (mémoire suivie par le rendu du GPU). CTRPluginFramework écrit octet par
// octet (3 accès par pixel sur l'écran du haut) : une notification de 200 x 32 coûtait de l'ordre de 20 000
// accès par image (estimation) et le jeu tombait à 15–24 images/s tant qu'elle était à l'écran (relevé du Mac le 02/12).
// Ici on dessine dans une copie en mémoire ordinaire, puis End() recopie seulement les mots de 4 octets
// touchés, d'un accès chacun. Une lecture de l'écran n'a lieu que là où il faut mélanger (pixels
// semi-transparents) ou compléter un mot à moitié couvert. Le résultat est identique, octet pour octet,
// au dessin direct (même codage des couleurs que CTRPluginFramework, voir FbPutDirect).
//
// L'image d'un écran est tournée : le pixel (x, y) est à l'octet x * stride + (239 - y) * bpp, une
// colonne de l'écran étant contiguë en mémoire.
#pragma once
#include <cstddef>
#include <cstdint>
#include <vector>

// Formats d'image des écrans (valeurs de GSPGPU_FramebufferFormat).
enum FbFormat { kFbRGBA8 = 0, kFbBGR8 = 1, kFbRGB565 = 2, kFbRGB5A1 = 3, kFbRGBA4 = 4 };

struct FbColor { uint8_t r = 0, g = 0, b = 0, a = 255; };

// Écriture et lecture directes d'un pixel, octet par octet, exactement comme CTRPluginFramework
// (PrivColor) : référence des tests et repli hors de la copie.
void    FbPutDirect(uint8_t *fb, uint32_t stride, int bpp, int format, int x, int y, const FbColor &c);
FbColor FbGetDirect(const uint8_t *fb, uint32_t stride, int bpp, int format, int x, int y);

class FbCanvas
{
public:
    static constexpr size_t kMaxBytes = 160u << 10; // au-delà, pas de copie (dessin direct)

    // Ouvre une copie de (x, y, w, h), coupée aux bords de l'écran (largeur screenW, hauteur 240).
    // Faux (et rien d'ouvert) si le rectangle est vide, trop grand ou l'image mal alignée.
    bool Begin(uint8_t *fb, uint32_t stride, int bpp, int format, int screenW, int x, int y, int w, int h);
    bool Active(void) const { return _on; }
    bool Contains(int x, int y) const { return _on && x >= _x && y >= _y && x < _x + _w && y < _y + _h; }
    // Pixel dans la copie (Contains doit être vrai).
    void    Put(int x, int y, const FbColor &c);
    FbColor Get(int x, int y);
    // Rectangle plein, coupé à la copie.
    void Fill(int x, int y, int w, int h, const FbColor &c);
    // Recopie les mots touchés dans l'écran et ferme la copie. Un dessin direct DANS le rectangle entre
    // Begin et End serait effacé : les textes de la police du plugin se dessinent après End.
    void End(void);

    // Accès à l'image de l'écran (mots de 4 octets), comptés pour les tests.
    uint32_t fbReads = 0, fbWrites = 0;

private:
    static constexpr uint8_t kLoaded = 0x10; // mot lu dans l'écran ; bits 0–3 : octets écrits

    uint8_t *Col(int c) { return reinterpret_cast<uint8_t *>(&_words[(size_t)c * _nw]); }
    size_t   Byte(int y) const { return (size_t)(_pad + (_y + _h - 1 - y) * _bpp); }
    void     Load(int c, int k);

    bool                  _on = false;
    uint8_t              *_fb = nullptr;
    uint32_t              _stride = 0;
    int                   _bpp = 0, _format = 0;
    int                   _x = 0, _y = 0, _w = 0, _h = 0;
    int                   _lo = 0, _pad = 0, _nw = 0; // début aligné de chaque colonne, décalage, mots par colonne
    std::vector<uint32_t> _words;
    std::vector<uint8_t>  _state;
};
