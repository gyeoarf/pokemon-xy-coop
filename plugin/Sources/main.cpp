// Plugin 3GX du mod coop Pokémon X/Y (spike 1).
// - dessine par-dessus le jeu sur les deux écrans (Hud.cpp)
// - parle au compagnon local par TCP 127.0.0.1:47810 (LocalLink.cpp)
// - envoie la position du stylet au compagnon (démo de bout en bout sans adresse mémoire du jeu)
#include <3ds.h>
#include <CTRPluginFramework.hpp>
#include <cstdio>
#include "Hud.hpp"
#include "LocalLink.hpp"

namespace CTRPluginFramework
{
    void PatchProcess(FwkSettings &settings)
    {
        // Laisse le jeu démarrer avant d'afficher quoi que ce soit.
        settings.WaitTimeToBoot = Seconds(3);
    }

    void OnExitProcess(void)
    {
        LocalLink::Stop();
    }

    // Exécuté à chaque image quand l'entrée est active : relaie le stylet au compagnon.
    static void TouchRelay(MenuEntry *)
    {
        static bool wasDown = false;
        static u32  lastSent = 0;
        bool down = Touch::IsDown();
        if (down)
        {
            UIntVector p = Touch::GetPosition();
            u32 key = (p.x << 16) | p.y;
            if (key != lastSent)
            {
                char buf[32];
                snprintf(buf, sizeof(buf), "TOUCH %u %u", (unsigned)p.x, (unsigned)p.y);
                LocalLink::SendLine(buf);
                lastSent = key;
            }
        }
        else if (wasDown)
        {
            LocalLink::SendLine("TOUCHUP");
            lastSent = 0;
        }
        wasDown = down;
    }

    int main(void)
    {
        PluginMenu *menu = new PluginMenu("Coop XY", 0, 1, 0,
            "Mod coop Pokemon X/Y - prototype.\nOuvrir ce menu : touche Select.");
        menu->SynchronizeWithFrame(true);

        MenuEntry *hud = new MenuEntry("Afficher le HUD coop", nullptr,
            [](MenuEntry *) { Hud::enabled = !Hud::enabled; },
            "Active ou masque le dessin par-dessus le jeu.");
        MenuEntry *touch = new MenuEntry("Partager le stylet", TouchRelay,
            "Envoie la position du stylet a l'ami (demo du repere).");
        touch->Enable();

        *menu += hud;
        *menu += touch;

        LocalLink::Start();
        OSD::Run(Hud::Draw);
        OSD::Notify("Coop XY charge");

        menu->Run();

        delete menu;
        return 0;
    }
}
