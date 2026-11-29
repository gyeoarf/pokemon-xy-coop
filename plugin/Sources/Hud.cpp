// Dessin par-dessus le jeu, sur les deux écrans (spike 1).
// Écran du haut : bandeau d'état. Écran du bas : panneau + repère de l'ami + écho du stylet.
#include "Hud.hpp"
#include "LocalLink.hpp"
#include "Log.hpp"
#include <CTRPluginFramework.hpp>
#include <cstdio>

using namespace CTRPluginFramework;

namespace Hud
{
    bool enabled = true;
    static u32 s_frame = 0;

    static void DrawTop(const Screen &s, const LocalLink::Snapshot &st)
    {
        char line[96];
        // Bandeau semi-compact en haut à gauche (400x240)
        s.DrawRect(4, 4, 250, 34, Color(0, 0, 0, 255));
        s.DrawRect(4, 4, 250, 34, st.connected ? Color::LimeGreen : Color::Orange, false);
        if (st.connected)
            snprintf(line, sizeof(line), "Coop XY | compagnon OK | %lu ms", (unsigned long)st.rttMs);
        else
            snprintf(line, sizeof(line), "Coop XY | compagnon: attente...");
        s.Draw(line, 8, 8, Color::White, Color(0, 0, 0, 0));
        if (!st.top.empty())
            s.DrawSysfont(st.top, 8, 20, Color::Yellow);
        else if (!st.connected && !st.lastError.empty())
            s.Draw(st.lastError, 8, 22, Color::Gray, Color(0, 0, 0, 0));
    }

    static void DrawBottom(const Screen &s, const LocalLink::Snapshot &st)
    {
        // Panneau en bas de l'écran du bas (320x240)
        s.DrawRect(0, 200, 320, 40, Color(16, 24, 64, 255));
        s.Draw("Coop XY - ecran du bas", 4, 204, Color::White, Color(0, 0, 0, 0));
        if (!st.bottom.empty())
            s.DrawSysfont(st.bottom, 4, 218, Color::SkyBlue);

        // Repère de l'ami (position envoyée par le compagnon)
        if (st.markVisible)
        {
            int x = st.markX < 4 ? 4 : (st.markX > 315 ? 315 : st.markX);
            int y = st.markY < 4 ? 4 : (st.markY > 195 ? 195 : st.markY);
            s.DrawRect(x - 4, y - 4, 9, 9, Color::Magenta);
            s.DrawRect(x - 5, y - 5, 11, 11, Color::White, false);
            if (!st.markLabel.empty())
                s.Draw(st.markLabel, x + 8 > 250 ? 250 : x + 8, y - 4, Color::Magenta, Color(0, 0, 0, 255));
        }

        // Petit témoin animé : prouve qu'on redessine à chaque image
        int t = (s_frame / 2) % 300;
        s.DrawRect(10 + t, 196, 10, 2, Color::Cyan);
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
        {
            s_frame++;
            DrawTop(screen, st);
        }
        else
            DrawBottom(screen, st);
        return true;
    }
}
