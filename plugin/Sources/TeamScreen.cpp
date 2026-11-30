// Écran d'équipe de l'ami : l'écran Pokémon du jeu, avec ses propres images (cartes, socles, fond,
// barre de PV, pastilles de statut, icônes) lues par le compagnon dans le jeu du joueur et envoyées par
// le lien local (lignes IMG), placées comme dans la mise en page du jeu (pokelist_lower.bclyt). Sans
// ces images (jeu non donné à coop), un dessin de repli aux mêmes places. Écran du haut : détail du
// Pokémon choisi (nature, talent, objet, attaques) et son icône en grand. Jeu en pause pendant
// l'affichage ; les deux écrans sont redessinés en entier, puis les tampons échangés (pas de
// scintillement), seulement quand quelque chose change.
#include "TeamScreen.hpp"
#include "TeamLayout.hpp"
#include "Hud.hpp"
#include "LocalLink.hpp"
#include <CTRPluginFramework.hpp>
#include <cstdio>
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
        if (auto bg = Ui("pokelist_bg"))
        {
            Tile(s, *bg, 0, 0, 320, 210);
            s.DrawRect(0, 210, 320, 30, kDark);
        }
        else
            Background(s, 320);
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

    static void DrawCard(const Screen &s, int slot, const LocalLink::MonCard &m, bool selected)
    {
        if (!m.valid)
            return;
        TeamLayout::Rect r = TeamLayout::Card(slot);
        const int cx = r.x + r.w / 2, cy = r.y + r.h / 2; // centre de la carte (repère du jeu)
        auto card = Ui(selected ? "pokelist_select" : "pokelist_0");
        if (card)
            Blit(s, *card, r.x, r.y, r.w, r.h);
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
        s.DrawSysfont(m.name.substr(0, 12), cx - 40, cy - 13, Color::White);
        if (!m.egg && m.gender < 2)
            TextCenter(s, m.gender == 0 ? "♂" : "♀", cx + 66, cy - 5, m.gender == 0 ? kMale : kFemale, true);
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
            TextCenter(s, "N.", cx + 10, cy - 23, Color::White, false);
            s.Draw(std::to_string(m.level), cx + 20, cy - 28, Color::White, Color(0, 0, 0, 0));
        }
        // Barre de PV : cadre 80 x 10 en (-15, +10) ; jauge 64 x 4 partant de x = -41.
        if (auto bar = Ui("hp_bar"))
            Blit(s, *bar, cx - 55, cy + 5, 80, 10);
        else
        {
            s.DrawRect(cx - 55, cy + 5, 80, 10, kDark);
            s.Draw("PV", cx - 54, cy + 5, Color::White, Color(0, 0, 0, 0));
        }
        const int fw = TeamLayout::HpWidth(m.hp, m.hpMax, 64);
        auto filler = Ui("hp_bar_filler");
        static const Color kTrough(64, 72, 72);
        if (filler)
            Blit(s, *filler, cx - 42, cy + 8, 64, 5, 255, &kTrough);
        else
            s.DrawRect(cx - 42, cy + 8, 64, 5, kTrough);
        if (fw > 0)
        {
            const Color &c = kHp[TeamLayout::HpColor(m.hp, m.hpMax)];
            if (filler)
                Blit(s, *filler, cx - 41, cy + 8, fw, 4, 255, &c);
            else
                s.DrawRect(cx - 41, cy + 8, fw, 4, c);
        }
        // PV : actuels centrés en -35, « / » en -15, max en +5 (ligne cy + 20).
        TextCenter(s, std::to_string(m.hp), cx - 35, cy + 20, Color::White, false);
        TextCenter(s, "/", cx - 15, cy + 20, Color::White, false);
        TextCenter(s, std::to_string(m.hpMax), cx + 5, cy + 20, Color::White, false);
        if (selected && !card) // curseur de repli ; le jeu change l'image de la carte
        {
            const int L = 10, T = 3;
            s.DrawRect(r.x, r.y, L, T, kSelMark);                 s.DrawRect(r.x, r.y, T, L, kSelMark);
            s.DrawRect(r.x + r.w - L, r.y, L, T, kSelMark);       s.DrawRect(r.x + r.w - T, r.y, T, L, kSelMark);
            s.DrawRect(r.x, r.y + r.h - T, L, T, kSelMark);       s.DrawRect(r.x, r.y + r.h - L, T, L, kSelMark);
            s.DrawRect(r.x + r.w - L, r.y + r.h - T, L, T, kSelMark); s.DrawRect(r.x + r.w - T, r.y + r.h - L, T, L, kSelMark);
        }
    }

    static void DrawTop(const Screen &s, const LocalLink::Snapshot &st, int sel)
    {
        if (auto bg = Ui("pokelist_bg"))
            Tile(s, *bg, 0, 0, 400, 240);
        else
            Background(s, 400);
        RoundRect(s, 10, 8, 380, 26, 10, kDark);
        std::string title = "Equipe de " + (st.nearName.empty() ? std::string("l'ami") : st.nearName);
        s.DrawSysfont(title, 22, 13, Color::White);
        RoundRect(s, 10, 42, 380, 170, 14, kCardEdge);
        RoundRect(s, 13, 45, 374, 164, 12, kCardFill);
        if (st.teamCount < 0)
            s.DrawSysfont("Equipe pas encore recue.", 26, 60, kText);
        else if (st.teamCount == 0)
            s.DrawSysfont("Aucun Pokemon.", 26, 60, kText);
        else if (sel >= 0 && sel < 6 && st.cards[sel].valid)
        {
            const std::string &d = !st.cards[sel].detail.empty() ? st.cards[sel].detail : st.team[sel];
            std::vector<std::string> parts; // une ligne par morceau « | »
            size_t pos = 0;
            while (pos <= d.size() && parts.size() < 10)
            {
                size_t sep = d.find(" | ", pos);
                parts.push_back(d.substr(pos, sep == std::string::npos ? std::string::npos : sep - pos));
                if (sep == std::string::npos) break;
                pos = sep + 3;
            }
            if (auto icon = IconFor(st.cards[sel])) // icône en grand (pixels nets), à droite
                Blit(s, *icon, 266, 70, 120, 90);
            int y = 52;
            for (size_t i = 0; i < parts.size(); i++)
            {
                s.DrawSysfont(parts[i].substr(0, 44), 26, y, i == 0 ? kDark : kText);
                y += (i == 0 ? 20 : 15);
            }
        }
    }

    static void s_help(const Screen &s)
    {
        s.Draw("Croix / stylet : choisir     B : fermer", 46, 222, Color::White, Color(0, 0, 0, 0));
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
            }
            sig += Ui("pokelist_0") ? "T" : "t";
            sig += Ui("hp_bar") ? "H" : "h";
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
