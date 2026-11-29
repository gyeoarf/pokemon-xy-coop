#pragma once
namespace CTRPluginFramework { class Screen; }

namespace Hud
{
    extern bool enabled;
    // Appelé par CTRPF à chaque image, une fois par écran.
    bool Draw(const CTRPluginFramework::Screen &screen);
}
