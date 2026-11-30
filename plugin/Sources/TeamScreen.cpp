// Écran d'équipe de l'ami (0.8), dessiné par le plugin dans le style de l'écran Pokémon du jeu :
// écran du bas, 6 cartes (niveau, nom, sexe, barre de PV, statut) ; écran du haut, détail du Pokémon
// choisi (nature, talent, objet, attaques). Jeu en pause pendant l'affichage. Chaque image redessine
// entièrement les deux écrans puis échange les tampons : pas d'image à moitié dessinée (scintillement).
// Icônes : images lues par le compagnon dans le jeu du joueur (lignes IMG), dessinées si présentes.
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

    // Image du jeu (envoyée par le compagnon), agrandie scale fois, centrée en (cx, cy), avec transparence.
    static void DrawImage(const Screen &s, const Image &img, int cx, int cy, int scale, int maxX, int maxY)
    {
        const int x0 = cx - img.w * scale / 2, y0 = cy - img.h * scale / 2;
        for (int y = 0; y < img.h; y++)
            for (int x = 0; x < img.w; x++)
            {
                const uint8_t *p = img.At(x, y);
                if (p[3] == 0)
                    continue;
                for (int dy = 0; dy < scale; dy++)
                    for (int dx = 0; dx < scale; dx++)
                    {
                        int px = x0 + x * scale + dx, py = y0 + y * scale + dy;
                        if (px < 0 || py < 0 || px >= maxX || py >= maxY)
                            continue;
                        if (p[3] == 255)
                        {
                            s.DrawPixel(px, py, Color(p[0], p[1], p[2]));
                            continue;
                        }
                        Color bg;
                        s.ReadPixel(px, py, bg);
                        const int a = p[3];
                        s.DrawPixel(px, py, Color((p[0] * a + bg.r * (255 - a)) / 255, (p[1] * a + bg.g * (255 - a)) / 255,
                                                  (p[2] * a + bg.b * (255 - a)) / 255));
                    }
            }
    }

    static std::shared_ptr<const Image> IconFor(const LocalLink::MonCard &m)
    {
        char key[32];
        snprintf(key, sizeof(key), m.egg ? "icon:egg" : "icon:%d", m.species);
        return LocalLink::GetImage(key);
    }

    static void DrawCard(const Screen &s, int slot, const LocalLink::MonCard &m, bool selected)
    {
        TeamLayout::Rect r = TeamLayout::Card(slot);
        if (!m.valid)
        {
            RoundRect(s, r.x, r.y, r.w, r.h, 16, kEmptyEdge);
            RoundRect(s, r.x + 2, r.y + 2, r.w - 4, r.h - 4, 14, kEmptyFill);
            return;
        }
        RoundRect(s, r.x, r.y, r.w, r.h, 16, kCardEdge);
        RoundRect(s, r.x + 3, r.y + 3, r.w - 6, r.h - 6, 13, selected ? kCardSel : kCardFill);
        // Icône du jeu du joueur si le compagnon l'a envoyée ; sinon rond avec l'initiale.
        if (auto icon = IconFor(m))
            DrawImage(s, *icon, r.x + 19, r.y + 19, 1, 320, 240);
        else
        {
            RoundRect(s, r.x + 8, r.y + 8, 22, 22, 11, m.shiny ? Color(250, 214, 90) : Color(196, 214, 196));
            if (!m.name.empty())
                s.Draw(std::string(1, m.name[0]), r.x + 16, r.y + 14, kDark, Color(0, 0, 0, 0));
        }
        char buf[32];
        if (!m.egg)
        {
            snprintf(buf, sizeof(buf), "N. %d", m.level);
            Pill(s, r.x + 58, r.y + 4, buf, kDark, Color::White);
        }
        s.DrawSysfont(m.name.substr(0, 12), r.x + 34, r.y + 18, kText);
        if (!m.egg && m.gender < 2)
            s.DrawSysfont(m.gender == 0 ? "♂" : "♀", r.x + r.w - 22, r.y + 18, m.gender == 0 ? kMale : kFemale);
        if (m.egg)
            return;
        // Barre de PV
        Pill(s, r.x + 10, r.y + 40, "PV", kDark, Color::White);
        const int bx = r.x + 36, by = r.y + 43, bw = 92;
        s.DrawRect(bx - 1, by - 1, bw + 2, 7, kDark);
        s.DrawRect(bx, by, bw, 5, Color(80, 90, 86));
        int fw = TeamLayout::HpWidth(m.hp, m.hpMax, bw);
        if (fw > 0)
            s.DrawRect(bx, by, fw, 5, kHp[TeamLayout::HpColor(m.hp, m.hpMax)]);
        snprintf(buf, sizeof(buf), "%d / %d", m.hp, m.hpMax);
        s.Draw(buf, r.x + 40, r.y + 53, kText, Color(0, 0, 0, 0));
        if (!m.status.empty())
            Pill(s, r.x + r.w - 40, r.y + 52, m.status, m.status == "KO" ? kSelMark : Color(200, 150, 40), Color::White);
        if (selected) // coins rouges, comme le curseur du jeu
        {
            const int L = 10, T = 3;
            s.DrawRect(r.x - 2, r.y - 2, L, T, kSelMark);           s.DrawRect(r.x - 2, r.y - 2, T, L, kSelMark);
            s.DrawRect(r.x + r.w - L + 2, r.y - 2, L, T, kSelMark); s.DrawRect(r.x + r.w - 1, r.y - 2, T, L, kSelMark);
            s.DrawRect(r.x - 2, r.y + r.h - 1, L, T, kSelMark);     s.DrawRect(r.x - 2, r.y + r.h - L + 2, T, L, kSelMark);
            s.DrawRect(r.x + r.w - L + 2, r.y + r.h - 1, L, T, kSelMark); s.DrawRect(r.x + r.w - 1, r.y + r.h - L + 2, T, L, kSelMark);
        }
    }

    static void DrawTop(const Screen &s, const LocalLink::Snapshot &st, int sel)
    {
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
            if (auto icon = IconFor(st.cards[sel]))
                DrawImage(s, *icon, 330, 100, 2, 400, 240);
            int y = 52;
            for (size_t i = 0; i < parts.size(); i++)
            {
                s.DrawSysfont(parts[i].substr(0, 44), 26, y, i == 0 ? kDark : kText);
                y += (i == 0 ? 20 : 15);
            }
        }
        s.Draw("Croix / stylet : choisir     B : fermer", 70, 222, Color::White, Color(0, 0, 0, 0));
    }

    void Show(void)
    {
        bool wasPaused = Process::IsPaused();
        if (!wasPaused)
            Process::Pause(false);
        Hud::suspended = true;
        int sel = 0;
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

            const Screen &bottom = OSD::GetBottomScreen();
            Background(bottom, 320);
            for (int i = 0; i < 6; i++)
                DrawCard(bottom, i, st.cards[i], i == sel);
            DrawTop(OSD::GetTopScreen(), st, sel);
            OSD::SwapBuffers();
            Sleep(Milliseconds(16));
        }
        Hud::suspended = false;
        if (!wasPaused)
            Process::Play();
    }
}
