// GameUi : dessin avec les images d'interface du jeu (envoyées par le compagnon, lues dans la ROM du
// joueur) : copie avec transparence et miroir, cadres à coins, textes rendus avec la police du jeu.
#pragma once
#include "ImageStore.hpp"
#include <memory>
#include <string>

namespace CTRPluginFramework { class Screen; struct Color; }

namespace GameUi
{
    // Copie locale de (x, y, w, h) sur cet écran (voir FbCanvas.hpp) : jusqu'à End, les dessins de GameUi
    // dans ce rectangle vont dans la copie, End la recopie d'un coup (bien moins d'accès lents à l'écran
    // dans Azahar). Faux si impossible : on dessine alors directement, comme avant. Les dessins de
    // CTRPluginFramework (s.Draw, s.DrawRect…) dans le rectangle se font après End, sinon ils sont effacés.
    bool Begin(const CTRPluginFramework::Screen &s, int x, int y, int w, int h);
    void End(void);
    // Rectangle plein (par la copie si elle est ouverte).
    void FillRect(const CTRPluginFramework::Screen &s, int x, int y, int w, int h,
                  const CTRPluginFramework::Color &c);
    // Image d'interface du jeu « ui:<nom> », nulle si le compagnon ne l'a pas (jeu non donné).
    std::shared_ptr<const Image> Ui(const char *name);
    // Copie img dans (x, y, w, h) (agrandie au plus proche), transparence, opacité globale, teinte
    // (multiplication) et miroirs facultatifs.
    void Blit(const CTRPluginFramework::Screen &s, const Image &img, int x, int y, int w, int h, int alpha = 255,
              const CTRPluginFramework::Color *tint = nullptr, bool flipX = false, bool flipY = false);
    // Cadre à partir d'un coin haut-gauche (et d'un coin bas-gauche s'il existe) : les autres coins par
    // miroir, les bords étirés depuis la dernière rangée du coin, l'intérieur rempli de son pixel intérieur.
    // Avec c : intérieur = c étiré (cadre wnd1 du jeu à trois textures).
    // corner > 0 : coins dessinés à cette taille (réduits) au lieu de leur taille d'origine.
    void Frame(const CTRPluginFramework::Screen &s, const Image &lt, const Image *ld, int x, int y, int w, int h,
               const Image *c = nullptr, int corner = 0);
    // Texte rendu avec la police du jeu (clé d'image) : align 0 = bord gauche en x, 1 = centré sur x ;
    // centré verticalement sur y. Renvoie la largeur dessinée, 0 si l'image manque.
    int Text(const CTRPluginFramework::Screen &s, const std::string &key, int x, int y, int align,
             const CTRPluginFramework::Color *tint = nullptr, int alpha = 255);
    // Largeur d'un texte rendu (0 s'il manque).
    int TextWidth(const std::string &key);
    // Rectangle arrondi plein (rayon r), pour les dessins de repli quand les images du jeu manquent.
    void RoundRect(const CTRPluginFramework::Screen &s, int x, int y, int w, int h, int r,
                   const CTRPluginFramework::Color &c);
}
