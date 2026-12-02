#include "LoopProbe.hpp"
#include "Log.hpp"
#include <CTRPluginFramework.hpp>
#include <cstdio>

using namespace CTRPluginFramework;

namespace LoopProbe
{
    static const u32 kLoopFn  = 0x00108A88; // bl 0x108A88 en 0x10682C (boucle principale, X/Y 1.0)
    static const u32 kBusy    = 0x08C67028; // u8 : 1 = main retirée au joueur (dialogue, scène, menu)
    static volatile u32 s_count = 0, s_busy = 0;
    static int s_state = 0;
    static u32 s_w0 = 0, s_w1 = 0;
    static Hook s_hook;

    // Appelé par le jeu, dans son fil, à chaque tour de boucle (registres gardés par CTRPF).
    static void OnLoop(void)
    {
        s_count = s_count + 1;
        if (*(volatile u8 *)kBusy)
            s_busy = s_busy + 1;
    }

    void Enable(void)
    {
        if (s_state != 0)
            return;
        s_w0 = *(volatile u32 *)kLoopFn;
        s_w1 = *(volatile u32 *)(kLoopFn + 4);
        // Le site d'appel doit être celui du jeu 1.0 : bl d'origine ou porte de Coop XY.
        u32 site = *(volatile u32 *)0x0010682C;
        if (site != 0xEB000895 && site != 0xEB10D5AB)
        {
            s_state = -2;
            COOP_LOG("crochet: site inattendu %08lX", (unsigned long)site);
            return;
        }
        HookResult r = s_hook.Initialize(kLoopFn, (u32)OnLoop).SetFlags(USE_LR_TO_RETURN | EXECUTE_OI_BEFORE_CB).Enable();
        if (r != HookResult::Success)
        {
            s_state = -1;
            COOP_LOG("crochet: refuse (%d), code %08lX %08lX", (int)r, (unsigned long)s_w0, (unsigned long)s_w1);
            return;
        }
        s_state = 1;
        COOP_LOG("crochet: pose, code %08lX %08lX", (unsigned long)s_w0, (unsigned long)s_w1);
    }

    bool Line(char *out, int size)
    {
        if (s_state == 0)
            return false;
        snprintf(out, size, "LOOPPROBE %d %lu %lu %08lX %08lX\n", s_state, (unsigned long)s_count, (unsigned long)s_busy,
                 (unsigned long)s_w0, (unsigned long)s_w1);
        return true;
    }
}
