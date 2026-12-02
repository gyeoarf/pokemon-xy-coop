// Écran d'équipe de l'ami : l'écran Pokémon du jeu, avec ses propres images (cartes, socles, fond,
// barre de PV, pastilles de statut, icônes) lues par le compagnon dans le jeu du joueur et envoyées par
// le lien local (lignes IMG), placées comme dans la mise en page du jeu (pokelist_lower.bclyt). Sans
// ces images (jeu non donné à coop), un dessin de repli aux mêmes places. Écran du haut : détail du
// Pokémon choisi (nature, talent, objet, attaques) et son icône en grand, sur les plaques et le
// filigrane du résumé du jeu. Jeu en pause pendant
// l'affichage ; les deux écrans sont redessinés en entier, puis les tampons échangés (pas de
// scintillement), seulement quand quelque chose change.
#include "TeamScreen.hpp"
#include "TeamLayout.hpp"
#include "Hud.hpp"
#include "LocalLink.hpp"
#include <CTRPluginFramework.hpp>
#include <cstdio>
#include <cstring>
#include <string>
#include <vector>

using namespace CTRPluginFramework;

namespace TeamScreen
{
    static const Color kBgTop(86, 158, 132), kBgBottom(52, 112, 94);
    static const Color kStripe(255, 255, 255, 18);
    static const Color kEmptyFill(74, 136, 112), kEmptyEdge(104, 166, 140);
    static const Color kCardFill(232, 242, 230), kCardSel(250, 252, 246), kCardEdge(118, 186, 64);
    static const Color kDark(44, 56, 52), kText(40, 40, 40);
    static const Color kHp[3] = {Color(80, 208, 80), Color(240, 200, 40), Color(232, 64, 48)};
    static const Color kMale(48, 112, 232), kFemale(232, 64, 96), kSelMark(224, 48, 40);

    // Rectangle arrondi plein (rayon r).
    static void RoundRect(const Screen &s, int x, int y, int w, int h, int r, const Color &c)
    {
        s.DrawRect(x + r, y, w - 2 * r, h, c);
        s.DrawRect(x, y + r, r, h - 2 * r, c);
        s.DrawRect(x + w - r, y + r, r, h - 2 * r, c);
        for (int dy = 0; dy < r; dy++)
            for (int dx = 0; dx < r; dx++)
            {
                int ex = r - dx - 1, ey = r - dy - 1; // distance au centre du coin
                if (ex * ex + ey * ey > r * r)
                    continue;
                s.DrawPixel(x + dx, y + dy, c);
                s.DrawPixel(x + w - 1 - dx, y + dy, c);
                s.DrawPixel(x + dx, y + h - 1 - dy, c);
                s.DrawPixel(x + w - 1 - dx, y + h - 1 - dy, c);
            }
    }

    static void Background(const Screen &s, int w)
    {
        for (int y = 0; y < 240; y++)
        {
            int t = y * 255 / 239;
            Color c((kBgTop.r * (255 - t) + kBgBottom.r * t) / 255, (kBgTop.g * (255 - t) + kBgBottom.g * t) / 255,
                    (kBgTop.b * (255 - t) + kBgBottom.b * t) / 255);
            s.DrawRect(0, y, w, 1, c);
            if ((y / 3) % 4 == 0) // rayures diagonales discrètes
                for (int x = (y * 2) % 24; x < w; x += 24)
                    s.DrawRect(x, y, 8, 1, Color(c.r + 8 > 255 ? 255 : c.r + 8, c.g + 8 > 255 ? 255 : c.g + 8, c.b + 8 > 255 ? 255 : c.b + 8));
        }
    }

    static void Pill(const Screen &s, int x, int y, const std::string &txt, const Color &bg, const Color &fg)
    {
        int w = (int)txt.size() * 6 + 8;
        RoundRect(s, x, y, w, 12, 5, bg);
        s.Draw(txt, x + 4, y + 1, fg, Color(0, 0, 0, 0));
    }

    static std::shared_ptr<const Image> Ui(const char *name)
    {
        return LocalLink::GetImage(std::string("ui:") + name);
    }

    // Copie une image du jeu dans le rectangle (x, y, w, h) (agrandie au plus proche), avec sa
    // transparence, une opacité globale (0..255) et une teinte facultative (multiplication).
    static void Blit(const Screen &s, const Image &img, int x, int y, int w, int h, int alpha = 255,
                     const Color *tint = nullptr)
    {
        const int maxX = s.IsTop ? 400 : 320, maxY = 240;
        for (int dy = 0; dy < h; dy++)
        {
            int py = y + dy;
            if (py < 0 || py >= maxY)
                continue;
            int sy = dy * img.h / h;
            for (int dx = 0; dx < w; dx++)
            {
                int px = x + dx;
                if (px < 0 || px >= maxX)
                    continue;
                const uint8_t *p = img.At(dx * img.w / w, sy);
                int a = p[3] * alpha / 255;
                if (a == 0)
                    continue;
                int r = p[0], g = p[1], b = p[2];
                if (tint)
                {
                    r = r * tint->r / 255;
                    g = g * tint->g / 255;
                    b = b * tint->b / 255;
                }
                if (a < 255)
                {
                    Color bg;
                    s.ReadPixel(px, py, bg);
                    r = (r * a + bg.r * (255 - a)) / 255;
                    g = (g * a + bg.g * (255 - a)) / 255;
                    b = (b * a + bg.b * (255 - a)) / 255;
                }
                s.DrawPixel(px, py, Color(r, g, b));
            }
        }
    }

    static void Tile(const Screen &s, const Image &img, int x, int y, int w, int h)
    {
        for (int dy = 0; dy < h; dy++)
            for (int dx = 0; dx < w; dx++)
            {
                const uint8_t *p = img.At(dx % img.w, dy % img.h);
                s.DrawPixel(x + dx, y + dy, Color(p[0], p[1], p[2]));
            }
    }

    // Texte centré horizontalement sur cx (police système si sys, sinon petite police 6 x 10).
    static void TextCenter(const Screen &s, const std::string &t, int cx, int cy, const Color &c, bool sys)
    {
        int w = (int)OSD::GetTextWidth(sys, t);
        if (sys)
            s.DrawSysfont(t, cx - w / 2, cy - 8, c);
        else
            s.Draw(t, cx - w / 2, cy - 5, c, Color(0, 0, 0, 0));
    }

    // Fond de l'écran du bas, comme le pic1 « 4c » de pokelist_lower.bclyt : texture pokelist_bg répétée
    // (matrice du matériau : rotation -30°, échelle 20 x 20) multipliée par un dégradé bilinéaire des
    // quatre couleurs de sommet (haut-gauche C4F4C2, haut-droit 7CD0B8, bas-gauche 5DAC95, bas-droit 296A57).
    static void LayoutBackground(const Screen &s, int w, int h, const Image *tex)
    {
        static const int kC[4][3] = {{0xC4, 0xF4, 0xC2}, {0x7C, 0xD0, 0xB8}, {0x5D, 0xAC, 0x95}, {0x29, 0x6A, 0x57}};
        const float c30 = 0.8660254f, s30 = -0.5f; // rotation -30°
        for (int y = 0; y < h; y++)
        {
            const int ty = y * 256 / h;
            int left[3], right[3];
            for (int k = 0; k < 3; k++)
            {
                left[k] = (kC[0][k] * (256 - ty) + kC[2][k] * ty) / 256;
                right[k] = (kC[1][k] * (256 - ty) + kC[3][k] * ty) / 256;
            }
            for (int x = 0; x < w; x++)
            {
                const int tx = x * 256 / w;
                int c[3];
                for (int k = 0; k < 3; k++)
                    c[k] = (left[k] * (256 - tx) + right[k] * tx) / 256;
                if (tex)
                {
                    float du = (float)x / w - 0.5f, dv = (float)y / h - 0.5f;
                    float ru = (du * c30 - dv * s30) * 20.f, rv = (du * s30 + dv * c30) * 20.f;
                    int u = (int)((ru - (float)(int)ru + 1.f) * tex->w) % tex->w;
                    int v = (int)((rv - (float)(int)rv + 1.f) * tex->h) % tex->h;
                    const uint8_t *p = tex->At(u < 0 ? u + tex->w : u, v < 0 ? v + tex->h : v);
                    for (int k = 0; k < 3; k++)
                        c[k] = c[k] * p[k] / 255;
                }
                s.DrawPixel(x, y, Color(c[0], c[1], c[2]));
            }
        }
    }

    // Texte avec contour noir d'un pixel et léger gras (niveau, PV : blanc cerné de noir comme le jeu).
    static void OutlinedText(const Screen &s, const std::string &t, int x, int y, const Color &fg, bool sys)
    {
        static const Color kBlack(16, 16, 16);
        for (int dy = -1; dy <= 1; dy++)
            for (int dx = -1; dx <= 2; dx++)
                if (dx || dy)
                {
                    if (sys) s.DrawSysfont(t, x + dx, y + dy, kBlack);
                    else s.Draw(t, x + dx, y + dy, kBlack, Color(0, 0, 0, 0));
                }
        for (int dx = 0; dx <= 1; dx++)
        {
            if (sys) s.DrawSysfont(t, x + dx, y, fg);
            else s.Draw(t, x + dx, y, fg, Color(0, 0, 0, 0));
        }
    }

    static void OutlinedCenter(const Screen &s, const std::string &t, int cx, int cy, const Color &fg)
    {
        int w = (int)OSD::GetTextWidth(true, t);
        OutlinedText(s, t, cx - w / 2, cy - 8, fg, true);
    }

    static void BoldText(const Screen &s, const std::string &t, int x, int y, const Color &c)
    {
        s.DrawSysfont(t, x, y, c);
        s.DrawSysfont(t, x + 1, y, c);
    }

    // Texte rendu avec la police du jeu (image envoyée par le compagnon) : align 0 = bord gauche en x,
    // 1 = centré sur x ; toujours centré verticalement sur y. tint : couleur (le texte est blanc).
    static bool TextImg(const Screen &s, const std::string &key, int x, int y, int align, const Color *tint = nullptr)
    {
        if (key.empty())
            return false;
        auto img = LocalLink::GetImage(key);
        if (!img)
            return false;
        Blit(s, *img, align == 1 ? x - img->w / 2 : x, y - img->h / 2, img->w, img->h, 255, tint);
        return true;
    }

    // Symbole du sexe dessiné à la taille du jeu (≈ 12 px), centré en (cx, cy), quand la police du jeu
    // n'est pas disponible.
    static void GenderMark(const Screen &s, int cx, int cy, bool male, const Color &c)
    {
        auto ring = [&](int ox, int oy) {
            for (int j = -5; j <= 5; j++)
                for (int i = -5; i <= 5; i++)
                {
                    int d2 = i * i + j * j;
                    if (d2 <= 20 && d2 >= 7)
                        s.DrawPixel(ox + i, oy + j, c);
                }
        };
        if (male)
        {
            ring(cx - 2, cy + 2);
            for (int k = 0; k < 5; k++) // tige en diagonale
            {
                s.DrawRect(cx + 1 + k, cy - 1 - k, 2, 2, c);
            }
            s.DrawRect(cx + 2, cy - 6, 5, 2, c); // pointe
            s.DrawRect(cx + 5, cy - 6, 2, 5, c);
        }
        else
        {
            ring(cx, cy - 3);
            s.DrawRect(cx - 1, cy + 1, 2, 6, c);
            s.DrawRect(cx - 3, cy + 4, 6, 2, c);
        }
    }

    // Crochet arrondi plein du curseur du jeu (arc de 3 px d'épaisseur), au coin (x, y) de la carte ;
    // (dx, dy) pointe vers l'intérieur de la carte.
    static void Bracket(const Screen &s, int x, int y, int dx, int dy, const Color &c)
    {
        const int R = 9, T = 3, L = 5;
        const int ox = x + dx * R, oy = y + dy * R; // centre de l'arc (coin intérieur)
        for (int j = 0; j < R; j++)
            for (int i = 0; i < R; i++)
            {
                // distance au centre de l'arc mesurée au centre du pixel (en demi-pixels)
                int d2 = (2 * i + 1) * (2 * i + 1) + (2 * j + 1) * (2 * j + 1);
                if (d2 <= 4 * R * R && d2 >= 4 * (R - T) * (R - T))
                    s.DrawPixel(ox - dx * (i + 1), oy - dy * (j + 1), c);
            }
        // bras droits prolongeant l'arc le long des bords
        s.DrawRect(dx > 0 ? ox : ox - L + 1, dy > 0 ? y : y - T + 1, L, T, c);
        s.DrawRect(dx > 0 ? x : x - T + 1, dy > 0 ? oy : oy - L + 1, T, L, c);
    }

    static std::shared_ptr<const Image> IconFor(const LocalLink::MonCard &m)
    {
        return m.icon.empty() ? nullptr : LocalLink::GetImage(m.icon);
    }

    // Pastille de statut du jeu (sick_icon_*), dans la langue du joueur.
    static std::shared_ptr<const Image> StatusIcon(const std::string &st)
    {
        static const char *const codes[][2] = {{"PAR", "sick_icon_01_mahi"}, {"SOM", "sick_icon_02_nemuri"},
            {"GEL", "sick_icon_03_koori"}, {"BRU", "sick_icon_04_yakedo"}, {"PSN", "sick_icon_05_doku"},
            {"TOX", "sick_icon_06_dokudoku"}, {"KO", "dead_icon"}};
        for (auto &c : codes)
            if (st == c[0])
                return Ui(c[1]);
        return nullptr;
    }

    static bool HoldsItem(const LocalLink::MonCard &m)
    {
        size_t p = m.detail.find("Objet : ");
        return p != std::string::npos && m.detail.compare(p + 8, 1, "-") != 0;
    }

    static void DrawBackgroundBottom(const Screen &s)
    {
        auto bg = Ui("pokelist_bg");
        LayoutBackground(s, 320, 210, bg.get());
        s.DrawRect(0, 210, 320, 30, Color(229, 229, 229)); // barre claire du bas, comme le jeu
    }

    static void DrawBase(const Screen &s, int slot)
    {
        TeamLayout::Rect b = TeamLayout::Base(slot);
        if (auto base = Ui("pokelist_base"))
        {
            Blit(s, *base, b.x, b.y, b.w, b.h, slot == 0 ? 150 : 100);
            if (slot == 0)
                if (auto top = Ui("pokelist_base_top"))
                    Blit(s, *top, b.x, b.y, b.w, b.h, 150);
        }
        else
        {
            RoundRect(s, b.x + 2, b.y + 2, b.w - 4, b.h - 4, 14, kEmptyFill);
        }
    }

    // Barre de PV du jeu (cadre 80 x 10 en (bx, by), jauge 64 x 4) et PV « actuels / max » dessous.
    static void DrawHpBar(const Screen &s, const LocalLink::MonCard &m, int bx, int by)
    {
        if (auto bar = Ui("hp_bar"))
            Blit(s, *bar, bx, by, 80, 10);
        else
        {
            s.DrawRect(bx, by, 80, 10, kDark);
            s.Draw("PV", bx + 1, by, Color::White, Color(0, 0, 0, 0));
        }
        const int fw = TeamLayout::HpWidth(m.hp, m.hpMax, 64);
        auto filler = Ui("hp_bar_filler");
        static const Color kTrough(64, 72, 72);
        if (filler)
            Blit(s, *filler, bx + 13, by + 3, 64, 5, 255, &kTrough);
        else
            s.DrawRect(bx + 13, by + 3, 64, 5, kTrough);
        if (fw > 0)
        {
            const Color &c = kHp[TeamLayout::HpColor(m.hp, m.hpMax)];
            if (filler) // couleurs de sommet du jeu : blanc en haut, 969696 en bas, puis teinte des PV
                for (int row = 0; row < 4; row++)
                {
                    int f = 255 - (255 - 0x96) * row / 3;
                    Color rc(c.r * f / 255, c.g * f / 255, c.b * f / 255);
                    Blit(s, *filler, bx + 14, by + 3 + row, fw, 1, 255, &rc);
                }
            else
                s.DrawRect(bx + 14, by + 3, fw, 4, c);
        }
        // PV : « / » centré en bx + 40 (ligne by + 15) ; les PV actuels finissent 5 px avant, les PV max
        // commencent 5 px après (mesuré sur le jeu), quel que soit le nombre de chiffres (« 60 / 120 » restait collé).
        auto hpImg = m.text[LocalLink::MonCard::kHp].empty() ? nullptr : LocalLink::GetImage(m.text[LocalLink::MonCard::kHp]);
        auto slImg = m.text[LocalLink::MonCard::kSlash].empty() ? nullptr : LocalLink::GetImage(m.text[LocalLink::MonCard::kSlash]);
        auto mxImg = m.text[LocalLink::MonCard::kHpMax].empty() ? nullptr : LocalLink::GetImage(m.text[LocalLink::MonCard::kHpMax]);
        if (hpImg && slImg && mxImg)
        {
            const int sx = bx + 40, y = by + 15, half = slImg->w / 2;
            Blit(s, *slImg, sx - half, y - slImg->h / 2, slImg->w, slImg->h);
            Blit(s, *hpImg, sx - half - 5 - hpImg->w, y - hpImg->h / 2, hpImg->w, hpImg->h);
            Blit(s, *mxImg, sx - half + slImg->w + 5, y - mxImg->h / 2, mxImg->w, mxImg->h);
        }
        else
        {
            OutlinedCenter(s, std::to_string(m.hp), bx + 20, by + 15, Color::White);
            OutlinedCenter(s, "/", bx + 40, by + 15, Color::White);
            OutlinedCenter(s, std::to_string(m.hpMax), bx + 60, by + 15, Color::White);
        }
    }

    static void DrawCard(const Screen &s, int slot, const LocalLink::MonCard &m, bool selected)
    {
        if (!m.valid)
            return;
        TeamLayout::Rect r = TeamLayout::Card(slot);
        const int cx = r.x + r.w / 2, cy = r.y + r.h / 2; // centre de la carte (repère du jeu)
        auto card = Ui(selected ? "pokelist_select" : "pokelist_0");
        static const Color kKoTint(255, 168, 160); // carte d'un Pokémon K.O. : teintée de rouge comme dans le jeu
        if (card)
            Blit(s, *card, r.x, r.y, r.w, r.h, 255, m.status == "KO" ? &kKoTint : nullptr);
        else
        {
            RoundRect(s, r.x + 2, r.y + 2, r.w - 4, r.h - 4, 14, kCardEdge);
            RoundRect(s, r.x + 5, r.y + 5, r.w - 10, r.h - 10, 11, selected ? kCardSel : kCardFill);
        }
        // Icône : 40 x 30 centrée en (-59, +10).
        if (auto icon = IconFor(m))
            Blit(s, *icon, cx - 79, cy - 25, 40, 30);
        else
            RoundRect(s, cx - 70, cy - 21, 22, 22, 11, m.shiny ? Color(250, 214, 90) : Color(196, 214, 196));
        if (HoldsItem(m))
            if (auto it = Ui("item_hold_icon"))
                Blit(s, *it, cx - 50, cy - 5, 10, 10);
        // Nom (gauche à cx - 40, centre vertical cy - 5) et sexe (centré en cx + 66).
        static const Color kBlack(0, 0, 0), kBlue(0, 112, 248), kPink(248, 72, 128);
        if (!TextImg(s, m.text[LocalLink::MonCard::kName], cx - 40, cy - 5, 0, &kBlack))
            BoldText(s, m.name.substr(0, 12), cx - 40, cy - 13, kBlack);
        if (!m.egg && m.gender < 2)
        {
            const Color &gc = m.gender == 0 ? kBlue : kPink;
            if (!TextImg(s, m.text[LocalLink::MonCard::kSex], cx + 66, cy - 5, 1, &gc))
                GenderMark(s, cx + 66, cy - 5, m.gender == 0, gc);
        }
        if (m.egg)
            return;
        // Niveau, ou pastille de statut à sa place (50 x 10 centrée en (25, 23)).
        auto st = m.status.empty() ? nullptr : StatusIcon(m.status);
        if (st)
            Blit(s, *st, cx, cy - 28, 50, 10);
        else if (!m.status.empty())
            Pill(s, cx, cy - 29, m.status, m.status == "KO" ? kSelMark : Color(200, 150, 40), Color::White);
        else
        {
            if (!TextImg(s, m.text[LocalLink::MonCard::kN], cx + 10, cy - 23, 1))
                OutlinedCenter(s, "N.", cx + 10, cy - 23, Color::White);
            if (!TextImg(s, m.text[LocalLink::MonCard::kLevel], cx + 20, cy - 23, 0))
                OutlinedText(s, std::to_string(m.level), cx + 20, cy - 31, Color::White, true);
        }
        // Barre de PV : cadre 80 x 10 en (-15, +10) ; jauge 64 x 4 partant de x = -41.
        DrawHpBar(s, m, cx - 55, cy + 5);
        if (selected) // curseur du jeu : quatre crochets rouges arrondis et épais, débordant un peu de la carte
        {
            static const Color kCursor(230, 40, 40);
            const int x0 = r.x, y0 = r.y, x1 = r.x + r.w - 1, y1 = r.y + r.h - 1; // collés à la carte
            Bracket(s, x0, y0, 1, 1, kCursor);
            Bracket(s, x1, y0, -1, 1, kCursor);
            Bracket(s, x0, y1, 1, -1, kCursor);
            Bracket(s, x1, y1, -1, -1, kCursor);
        }
    }

    // Encre lisible sur une image du jeu : noir sur une plaque claire, blanc sur une plaque sombre
    // (couleurs des textures inconnues d'avance, elles viennent du jeu du joueur).
    static Color InkOn(const Image *img)
    {
        static const Color kInk(40, 40, 40);
        if (!img)
            return kInk;
        long sum = 0, n = 0;
        for (int y = 0; y < img->h; y++)
            for (int x = 0; x < img->w; x++)
            {
                const uint8_t *p = img->At(x, y);
                if (p[3] < 128)
                    continue;
                sum += (p[0] * 30 + p[1] * 59 + p[2] * 11) / 100;
                n++;
            }
        return n && sum / n < 110 ? Color::White : kInk;
    }

    // Plaque étirée en largeur sans déformer ses bouts arrondis : bouts de la moitié de sa hauteur,
    // milieu étiré (text_base du résumé du jeu).
    static void Plate(const Screen &s, const Image &img, int x, int y, int w, int h)
    {
        const int cap = img.w >= 2 * (img.h / 2) + 2 ? img.h / 2 : img.w / 3; // largeur du bout (source)
        const int dcap = cap * h / img.h;                                          // à l'écran
        for (int dy = 0; dy < h; dy++)
        {
            int sy = dy * img.h / h;
            for (int dx = 0; dx < w; dx++)
            {
                int sx;
                if (dx < dcap)
                    sx = dx * cap / (dcap ? dcap : 1);
                else if (dx >= w - dcap)
                    sx = img.w - cap + (dx - (w - dcap)) * cap / (dcap ? dcap : 1);
                else
                    sx = cap + (dx - dcap) * (img.w - 2 * cap) / (w - 2 * dcap > 0 ? w - 2 * dcap : 1);
                const uint8_t *p = img.At(sx < img.w ? sx : img.w - 1, sy);
                if (p[3] == 0)
                    continue;
                Color c(p[0], p[1], p[2]);
                if (p[3] < 255)
                {
                    Color bg;
                    s.ReadPixel(x + dx, y + dy, bg);
                    c = Color((p[0] * p[3] + bg.r * (255 - p[3])) / 255, (p[1] * p[3] + bg.g * (255 - p[3])) / 255,
                              (p[2] * p[3] + bg.b * (255 - p[3])) / 255);
                }
                s.DrawPixel(x + dx, y + dy, c);
            }
        }
    }

    // Panneau aux coins arrondis rempli d'une texture du jeu répétée (para_bg1), sinon d'une couleur.
    static void Panel(const Screen &s, int x, int y, int w, int h, const Image *tex, const Color &fill)
    {
        const int r = 8;
        for (int dy = 0; dy < h; dy++)
            for (int dx = 0; dx < w; dx++)
            {
                int ex = dx < r ? r - dx - 1 : (dx >= w - r ? dx - (w - r) : -1);
                int ey = dy < r ? r - dy - 1 : (dy >= h - r ? dy - (h - r) : -1);
                if (ex >= 0 && ey >= 0 && ex * ex + ey * ey > r * r)
                    continue;
                if (tex)
                {
                    const uint8_t *p = tex->At(dx % tex->w, dy % tex->h);
                    s.DrawPixel(x + dx, y + dy, Color(p[0], p[1], p[2]));
                }
                else
                    s.DrawPixel(x + dx, y + dy, fill);
            }
    }

    // Un texte du détail : image rendue avec la police du jeu (teinte ink), sinon police système.
    static void Field(const Screen &s, const LocalLink::MonCard &m, int k, const std::string &fallback, int x, int y,
                      int align, const Color &ink)
    {
        if (TextImg(s, m.text[k], x, y, align, &ink) || fallback.empty())
            return;
        std::string t = fallback.substr(0, 28);
        int w = (int)OSD::GetTextWidth(true, t);
        s.DrawSysfont(t, align == 1 ? x - w / 2 : x, y - 8, ink);
    }

    // Écran du haut : détail du Pokémon choisi, avec les images du résumé du jeu (a/0/0/0) quand le
    // compagnon les a envoyées. Fond de l'écran du bas (même texture et mêmes couleurs) ; à gauche, plaque
    // du nom, niveau et PV, grande icône sur le filigrane de Poké Ball ; à droite, nature, talent et objet
    // sur le fond des caractéristiques, puis les quatre attaques sur leurs plaques.
    static void DrawTop(const Screen &s, const LocalLink::Snapshot &st, int sel)
    {
        auto bg = Ui("pokelist_bg");
        LayoutBackground(s, 400, 240, bg.get());
        static const Color kPlateFill(250, 250, 246);
        if (st.teamCount <= 0 || sel < 0 || sel >= 6 || !st.cards[sel].valid)
        {
            Panel(s, 60, 100, 280, 40, nullptr, kPlateFill);
            TextCenter(s, st.teamCount < 0 ? "Equipe pas encore recue." : "Aucun Pokemon.", 200, 120, kText, true);
            return;
        }
        const LocalLink::MonCard &m = st.cards[sel];
        typedef LocalLink::MonCard MC;
        // Morceaux du détail (« | ») : repli en police système quand une image manque.
        const std::string &d = !m.detail.empty() ? m.detail : st.team[sel];
        std::vector<std::string> parts;
        for (size_t pos = 0; pos <= d.size() && parts.size() < 12;)
        {
            size_t sep = d.find(" | ", pos);
            parts.push_back(d.substr(pos, sep == std::string::npos ? std::string::npos : sep - pos));
            if (sep == std::string::npos) break;
            pos = sep + 3;
        }
        auto find = [&](const char *prefix) {
            for (auto &p : parts)
                if (!p.compare(0, strlen(prefix), prefix))
                    return p;
            return std::string();
        };
        std::vector<std::string> moves;
        for (auto &p : parts)
            if (!p.compare(0, 2, "- "))
                moves.push_back(p.substr(2));

        // Filigrane et grande icône (pixels nets), à gauche.
        if (auto mark = Ui("bg_ballmark"))
            Blit(s, *mark, 14, 96, 180, 120, 200);
        if (auto icon = IconFor(m))
            Blit(s, *icon, 44, 106, 120, 90);

        // Plaque du nom : nom et sexe (police du jeu), étoile des chromatiques.
        auto plate = Ui("text_base");
        if (plate)
            Plate(s, *plate, 8, 10, 196, 26);
        else
            Panel(s, 8, 10, 196, 26, nullptr, kPlateFill);
        const Color ink = InkOn(plate.get());
        static const Color kBlue(0, 112, 248), kPink(248, 72, 128);
        Field(s, m, MC::kName, m.name, 20, 23, 0, ink);
        if (!m.egg && m.gender < 2)
        {
            const Color &gc = m.gender == 0 ? kBlue : kPink;
            if (!TextImg(s, m.text[MC::kSex], 190, 23, 1, &gc))
                GenderMark(s, 190, 23, m.gender == 0, gc);
        }
        if (m.shiny)
            if (auto star = Ui("rare_icon"))
                Blit(s, *star, 166, 23 - star->h / 2, star->w, star->h);
        if (m.egg)
        {
            Panel(s, 212, 10, 180, 30, nullptr, kPlateFill);
            TextCenter(s, "Il eclora bientot ?", 302, 25, kText, true);
            return;
        }
        // Espèce (Pokémon surnommé) sur une petite plaque, sous le nom.
        if (!m.text[MC::kSpecies].empty() || parts[0].find(" (") != std::string::npos)
        {
            if (plate)
                Plate(s, *plate, 16, 40, 150, 20);
            else
                Panel(s, 16, 40, 150, 20, nullptr, kPlateFill);
            std::string sp = parts[0].find(" (") != std::string::npos ? parts[0].substr(parts[0].find(" (") + 2) : "";
            if (!sp.empty() && sp.back() == ')') sp.pop_back();
            Field(s, m, MC::kSpecies, sp, 26, 50, 0, ink);
        }
        // Niveau (ou pastille de statut) et barre de PV, cernés de noir comme dans le jeu.
        auto status = m.status.empty() ? nullptr : StatusIcon(m.status);
        if (status)
            Blit(s, *status, 18, 70, 50, 10);
        else
        {
            if (!TextImg(s, m.text[MC::kN], 24, 75, 1))
                OutlinedCenter(s, "N.", 24, 75, Color::White);
            if (!TextImg(s, m.text[MC::kLevel], 34, 75, 0))
                OutlinedText(s, std::to_string(m.level), 34, 67, Color::White, true);
        }
        DrawHpBar(s, m, 96, 70);

        // Nature, talent, objet.
        auto para = Ui("para_bg1");
        Panel(s, 212, 10, 180, 72, para.get(), kPlateFill);
        const Color pInk = InkOn(para.get());
        Field(s, m, MC::kNature, find("Nature : "), 222, 24, 0, pInk);
        Field(s, m, MC::kAbility, find("Talent : "), 222, 46, 0, pInk);
        Field(s, m, MC::kItem, find("Objet : "), 222, 68, 0, pInk);

        // Attaques : plaques du jeu (waza_plate), nom centré.
        auto wp = Ui("waza_plate");
        const Color wink = InkOn(wp.get());
        for (int k = 0; k < 4; k++)
        {
            const int y = 90 + k * 37;
            const bool has = !m.text[MC::kMove1 + k].empty() || k < (int)moves.size();
            if (wp)
                Blit(s, *wp, 212, y, 180, 34, has ? 255 : 110);
            else
                Panel(s, 212, y, 180, 34, nullptr, has ? kPlateFill : Color(200, 214, 200));
            if (has)
                Field(s, m, MC::kMove1 + k, k < (int)moves.size() ? moves[k] : "", 302, y + 17, 1, wink);
        }
    }

    // Bouton retour du jeu (flèche du PSS) en bas à droite, comme dans les menus du jeu : plus de ligne
    // d'aide en texte système (jugée hors du style du jeu, 02/12). B ou un appui dessus ferme.
    static const int kBackX = 287, kBackY = 207, kBackS = 30;

    static void s_help(const Screen &s)
    {
        if (auto back = Ui("return_pss"))
            Blit(s, *back, kBackX, kBackY, kBackS, kBackS);
        else
        {
            RoundRect(s, kBackX, kBackY, kBackS, kBackS, 8, Color(250, 250, 250));
            s.DrawSysfont("B", kBackX + 11, kBackY + 7, kDark);
        }
    }

    void Show(void)
    {
        bool wasPaused = Process::IsPaused();
        if (!wasPaused)
            Process::Pause(false);
        Hud::suspended = true;
        int sel = 0, dirty = 2;
        std::string lastSig;
        // Laisser relâcher la touche qui a ouvert l'écran.
        for (int i = 0; i < 30; i++)
        {
            Controller::Update();
            if (!Controller::GetKeysDown())
                break;
            Sleep(Milliseconds(16));
        }
        for (;;)
        {
            Controller::Update();
            LocalLink::Snapshot st = LocalLink::Get();
            int count = 0;
            for (int i = 0; i < 6; i++)
                if (st.cards[i].valid) count = i + 1;
            if (Controller::IsKeyPressed(Key::B) || Controller::IsKeyPressed(Key::Start))
                break;
            if (Controller::IsKeyPressed(Key::DPadLeft))  sel = TeamLayout::Move(sel, -1, 0, count);
            if (Controller::IsKeyPressed(Key::DPadRight)) sel = TeamLayout::Move(sel, 1, 0, count);
            if (Controller::IsKeyPressed(Key::DPadUp))    sel = TeamLayout::Move(sel, 0, -1, count);
            if (Controller::IsKeyPressed(Key::DPadDown))  sel = TeamLayout::Move(sel, 0, 1, count);
            if (Touch::IsDown())
            {
                UIntVector p = Touch::GetPosition();
                if ((int)p.x >= kBackX && (int)p.x < kBackX + kBackS && (int)p.y >= kBackY && (int)p.y < kBackY + kBackS)
                    break;
                int t = TeamLayout::CardAt((int)p.x, (int)p.y);
                if (t >= 0 && t < count)
                    sel = t;
            }
            if (sel >= count)
                sel = count > 0 ? count - 1 : 0;

            // Signature de ce qui est affiché : on ne redessine (deux fois, un par tampon) que si elle change.
            std::string sig = std::to_string(sel) + "|" + std::to_string(st.teamCount) + "|" + st.nearName;
            for (int i = 0; i < 6; i++)
            {
                const LocalLink::MonCard &m = st.cards[i];
                sig += "|" + std::to_string(m.valid) + m.name + std::to_string(m.hp) + "/" + std::to_string(m.level) +
                       m.status + m.icon + (IconFor(m) ? "+" : "-") + std::to_string(m.detail.size());
                for (int k = 0; k < LocalLink::MonCard::kTexts; k++)
                    sig += m.text[k] + (m.text[k].empty() || LocalLink::GetImage(m.text[k]) ? "" : "?");
            }
            sig += Ui("pokelist_0") ? "T" : "t";
            sig += Ui("hp_bar") ? "H" : "h";
            sig += Ui("return_pss") ? "R" : "r";
            sig += Ui("text_base") ? "P" : "p"; // images du résumé (écran du haut)
            sig += Ui("waza_plate") ? "W" : "w";
            sig += Ui("para_bg1") ? "S" : "s";
            sig += Ui("bg_ballmark") ? "M" : "m";
            if (sig != lastSig)
            {
                lastSig = sig;
                dirty = 2;
            }
            if (dirty > 0)
            {
                dirty--;
                const Screen &bottom = OSD::GetBottomScreen();
                DrawBackgroundBottom(bottom);
                for (int i = 0; i < 6; i++)
                    DrawBase(bottom, i);
                for (int i = 0; i < 6; i++)
                    DrawCard(bottom, i, st.cards[i], i == sel);
                s_help(bottom);
                DrawTop(OSD::GetTopScreen(), st, sel);
                OSD::SwapBuffers();
            }
            Sleep(Milliseconds(16));
        }
        Hud::suspended = false;
        if (!wasPaused)
            Process::Play();
    }
}
