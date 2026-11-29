// Dessin par-dessus le jeu, sur les deux écrans (spike 1).
// Écran du haut : une ligne d'état en haut à droite. Écran du bas : repère de l'ami, panneau
// détaillé seulement si on le demande dans le menu (replié par défaut).
#include "Hud.hpp"
#include "LocalLink.hpp"
#include "Log.hpp"
#include <CTRPluginFramework.hpp>
#include <cstdio>
#include <cstring>
#include <string>

using namespace CTRPluginFramework;

namespace Hud
{
    bool enabled = true;
    bool details = false;

    // Police de Screen::Draw : 6 px de large, 10 px de haut.
    static constexpr int kCharW = 6;

    static void DrawTop(const Screen &s, const LocalLink::Snapshot &st)
    {
        // Une seule ligne fine dans le coin haut DROIT (400x240) : le jeu place ses bulles de
        // dialogue en haut à gauche (vu à Quenelles), il ne faut pas les recouvrir.
        char line[64];
        if (!st.connected)
            snprintf(line, sizeof(line), "Coop : compagnon absent");
        else if (!st.top.empty())
            snprintf(line, sizeof(line), "%s", st.top.c_str());
        else
            snprintf(line, sizeof(line), "Coop : en ligne");
        int len = (int)strlen(line);
        if (len > 60) { line[60] = 0; len = 60; }
        int w = len * kCharW + 6;
        int x = 400 - w - 2;
        s.DrawRect(x, 2, w, 13, Color(0, 0, 0, 255));
        s.DrawRect(x, 2, 2, 13, st.connected ? Color::LimeGreen : Color::Orange); // témoin d'état
        s.Draw(line, x + 4, 4, Color::White, Color(0, 0, 0, 0));

        // L'ami est juste devant : rappel de la touche A, en bas à droite.
        if (st.near)
        {
            char hint[64];
            snprintf(hint, sizeof(hint), "A : %s", st.nearName.empty() ? "l'ami" : st.nearName.c_str());
            int hw = (int)strlen(hint) * kCharW + 6;
            s.DrawRect(400 - hw - 2, 240 - 17, hw, 13, Color(0, 0, 0, 255));
            s.Draw(hint, 400 - hw + 1, 240 - 15, Color::Yellow, Color(0, 0, 0, 0));
        }
    }

    static void DrawBottom(const Screen &s, const LocalLink::Snapshot &st)
    {
        // Repère de l'ami (position envoyée par le compagnon)
        if (st.markVisible)
        {
            int x = st.markX < 4 ? 4 : (st.markX > 315 ? 315 : st.markX);
            int y = st.markY < 4 ? 4 : (st.markY > 235 ? 235 : st.markY);
            s.DrawRect(x - 4, y - 4, 9, 9, Color::Magenta);
            s.DrawRect(x - 5, y - 5, 11, 11, Color::White, false);
            if (!st.markLabel.empty())
                s.Draw(st.markLabel, x + 8 > 250 ? 250 : x + 8, y - 4, Color::Magenta, Color(0, 0, 0, 255));
        }
        if (!details)
            return; // replié par défaut : l'écran tactile reste libre (croix du menu X, etc.)

        // Panneau détaillé (menu du plugin) : en haut de l'écran du bas. La ligne du compagnon
        // (équipe de l'ami, « A | B | C ») est coupée aux « | » pour tenir dans 320 px.
        static constexpr int kMaxChars = (320 - 8) / kCharW; // 52
        static constexpr int kMaxLines = 4;
        std::string lines[kMaxLines];
        int n = 0;
        const std::string &src = !st.bottom.empty() ? st.bottom
                               : (!st.connected ? st.lastError : st.bottom);
        size_t pos = 0;
        while (pos < src.size() && n < kMaxLines)
        {
            size_t sep = src.find(" | ", pos);
            std::string part = src.substr(pos, sep == std::string::npos ? std::string::npos : sep - pos);
            pos = sep == std::string::npos ? src.size() : sep + 3;
            if (n > 0 && lines[n - 1].size() + 3 + part.size() <= (size_t)kMaxChars)
                lines[n - 1] += " | " + part;
            else
            {
                if (part.size() > (size_t)kMaxChars)
                    part.resize(kMaxChars);
                lines[n++] = part;
            }
        }
        s.DrawRect(0, 0, 320, 14 + 12 * n, Color(16, 24, 64, 255));
        char line[64];
        snprintf(line, sizeof(line), "Coop XY | lien local %lu ms", (unsigned long)st.rttMs);
        s.Draw(line, 4, 2, Color::White, Color(0, 0, 0, 0));
        Color c = !st.bottom.empty() ? Color::SkyBlue : Color::Gray;
        for (int i = 0; i < n; i++)
            s.Draw(lines[i], 4, 14 + 12 * i, c, Color(0, 0, 0, 0));
    }

    bool Draw(const Screen &screen)
    {
        static int calls = 0;
        if (calls < 2) COOP_LOG("hud: premier dessin, ecran %s", screen.IsTop ? "haut" : "bas");
        calls++;
        if (!enabled)
            return false;
        LocalLink::Snapshot st = LocalLink::Get();
        if (screen.IsTop)
            DrawTop(screen, st);
        else
            DrawBottom(screen, st);
        return true;
    }
}
