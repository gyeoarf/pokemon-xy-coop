#pragma once
namespace CTRPluginFramework { class Screen; }

namespace Hud
{
    extern bool enabled;
    extern bool details; // panneau détaillé de l'écran du bas (replié par défaut)
    extern bool suspended; // un écran du plugin occupe les deux écrans : ne rien dessiner par-dessus
    // Appelé par CTRPF à chaque image, une fois par écran.
    bool Draw(const CTRPluginFramework::Screen &screen);
}
