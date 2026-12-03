#include "LoopProbe.hpp"
#include "Log.hpp"
#include <CTRPluginFramework.hpp>
#include <cstdio>
#include <cstdlib>

using namespace CTRPluginFramework;

namespace LoopProbe
{
    static const u32 kLoopFn  = 0x00108A88; // bl 0x108A88 en 0x10682C (boucle principale, X/Y 1.0)
    static const u32 kSite    = 0x0010682C;
    static const u32 kOrigBL  = 0xEB000895; // bl 0x108A88 : porte du compagnon absente
    static const u32 kCaveBL  = 0xEB10D5AB; // bl 0x53BEE0 : porte du compagnon posée
    static const u32 kBusy    = 0x08C67028; // u8 : 1 = main retirée au joueur (dialogue, scène, menu)
    static const u32 kProc    = 0x08C6701C; // processus en cours (combat, scène, menu) : 0 = aucun
    static const u32 kLoadFn  = 0x003B880C; // chargement d'une carte (push {r4-r12, lr} ; mov r6, r0)
    static const u32 kZone    = 0x08C67180; // u16 : carte courante
    static const u32 kMbox    = 0x0053BF80; // boîte aux lettres de la porte (docs/porte-appel.s)
    static const u32 kMagic   = 0x47554C50; // « PLUG » en +0x24 : la porte du plugin est prête
    // Tours de boucle (60 par seconde de jeu) pendant lesquels un appel « si le jeu est libre » est
    // refusé après un changement de carte ou après que le jeu a rendu la main au joueur (chargement,
    // dialogue, menu, combat). Relevé du Mac (02/12) : la main revient ~33 images après la fin d'un
    // chargement. Le détour de la fonction de chargement, posé, ne s'est jamais déclenché (essai du
    // 03/12) : la règle ne dépend que de la carte courante et de la main, lues à chaque tour.
    static const u32 kSettle  = 120;

    static volatile u32 s_count = 0, s_busy = 0;
    static volatile u32 s_loads = 0, s_loadAt = 0, s_calls = 0, s_refused = 0;
    static volatile u32 s_calmAt = 0; // dernier tour où la carte a changé ou la main était retirée
    static u16 s_zone = 0xFFFF;
    static volatile bool s_gate = false;
    static int s_state = 0, s_loadState = 0;
    static u32 s_w0 = 0, s_w1 = 0;
    static Hook s_hook, s_loadHook;

    typedef u32 (*GameFn)(u32, u32, u32, u32);

    // Appel de l'étape 3b. s_pcState : 0 libre, 1 posé par le fil du lien, 4 en cours dans le fil du jeu,
    // 2 fait. Un appel pas pris en 1,5 s est abandonné (jamais exécuté en retard : Coop XY a renoncé).
    static const u32 kVirt = 0xB0F00000, kVirtSize = 0x100;
    struct PendingCall
    {
        u32 seq, flag, fn, a[4], len, nrel, rel[8];
        u8  buf[kVirtSize];
    };
    static PendingCall s_pc;
    static volatile u32 s_pcState = 0, s_pcStatus = 0, s_pcResult = 0, s_pcWhy = 0;
    static volatile u64 s_pcAt = 0;
    static const u64 kPcMax = 268111856ULL * 3 / 2; // 1,5 s en tops de l'horloge du système
    // Mémoire donnée au jeu pour l'appel (entrée de création, apparence) : gardée jusqu'au suivant.
    static u8 s_data[kVirtSize] __attribute__((aligned(16)));

    static u32 Reloc(u32 v)
    {
        if (v >= kVirt && v < kVirt + kVirtSize)
            return (u32)s_data + (v - kVirt);
        return v;
    }

    // Pourquoi un appel « si le jeu est libre » est refusé à ce tour (0 = libre).
    static u32 NotCalm(void)
    {
        if (*(volatile u32 *)kProc != 0)
            return 1;
        if (*(volatile u8 *)kBusy != 0)
            return 2;
        if (s_count - s_calmAt < kSettle)
            return 3;
        return 0;
    }

    // Fil du jeu, porte du plugin active, boîte libre.
    static void RunPendingCall(void)
    {
        if (!__sync_bool_compare_and_swap(&s_pcState, 1, 4))
            return; // abandonné entre-temps par le fil du lien
        PendingCall &c = s_pc;
        if (svcGetSystemTick() - s_pcAt > kPcMax)
        {
            s_pcWhy = 5;
            s_pcStatus = 9;
            __sync_synchronize();
            s_pcState = 2;
            return;
        }
        if (c.flag == 3)
        {
            u32 why = NotCalm();
            if (why != 0)
            {
                s_pcWhy = why;
                s_pcStatus = 4;
                s_refused = s_refused + 1;
                __sync_synchronize();
                s_pcState = 2;
                return;
            }
        }
        for (u32 i = 0; i < kVirtSize; i++)
            s_data[i] = i < c.len ? c.buf[i] : 0;
        for (u32 i = 0; i < c.nrel; i++)
        {
            u32 *w = (u32 *)(s_data + c.rel[i]);
            *w = Reloc(*w);
        }
        s_calls = s_calls + 1;
        u32 r = ((GameFn)c.fn)(Reloc(c.a[0]), Reloc(c.a[1]), Reloc(c.a[2]), Reloc(c.a[3]));
        s_pcResult = r;
        s_pcWhy = 0;
        s_pcStatus = 0;
        __sync_synchronize();
        s_pcState = 2;
    }

    static int HexVal(char c)
    {
        if (c >= '0' && c <= '9') return c - '0';
        if (c >= 'a' && c <= 'f') return c - 'a' + 10;
        if (c >= 'A' && c <= 'F') return c - 'A' + 10;
        return -1;
    }

    bool QueueCall(const char *args, char *out, int size)
    {
        u32 seq = strtoul(args, nullptr, 10);
        if (!s_gate || s_pcState != 0)
        {
            snprintf(out, size, "PCALLED %lu 9 0 %d\n", (unsigned long)seq, s_gate ? 8 : 7);
            return false;
        }
        PendingCall &c = s_pc;
        const char *p = args;
        char *end;
        u32 v[7];
        for (int i = 0; i < 7; i++)
        {
            v[i] = strtoul(p, &end, i < 2 ? 10 : 16);
            if (end == p) { snprintf(out, size, "PCALLED %lu 9 0 6\n", (unsigned long)seq); return false; }
            p = end;
        }
        c.seq = v[0]; c.flag = v[1]; c.fn = v[2];
        for (int i = 0; i < 4; i++) c.a[i] = v[3 + i];
        while (*p == ' ') p++;
        c.len = 0;
        if (*p != '-')
            while (HexVal(p[0]) >= 0 && HexVal(p[1]) >= 0 && c.len < kVirtSize)
            {
                c.buf[c.len++] = (u8)(HexVal(p[0]) << 4 | HexVal(p[1]));
                p += 2;
            }
        while (*p && *p != ' ') p++;
        while (*p == ' ') p++;
        c.nrel = 0;
        if (*p != '-')
            while (*p && c.nrel < 8)
            {
                u32 off = strtoul(p, &end, 10);
                if (end == p) break;
                if (off + 4 <= c.len && off % 4 == 0)
                    c.rel[c.nrel++] = off;
                p = end;
                if (*p == ',') p++;
            }
        if ((c.flag != 1 && c.flag != 3) || c.fn < 0x00100000 || c.fn >= 0x00600000)
        {
            snprintf(out, size, "PCALLED %lu 9 0 6\n", (unsigned long)seq);
            return false;
        }
        s_pcAt = svcGetSystemTick();
        __sync_synchronize();
        s_pcState = 1;
        return true;
    }

    bool TakeCallResult(char *out, int size)
    {
        if (s_pcState == 1 && svcGetSystemTick() - s_pcAt > kPcMax * 4 / 3 &&
            __sync_bool_compare_and_swap(&s_pcState, 1, 0))
        {
            // Jamais pris par le jeu (porte du compagnon reposée, jeu en pause) : abandonné.
            snprintf(out, size, "PCALLED %lu 9 0 5\n", (unsigned long)s_pc.seq);
            return true;
        }
        if (s_pcState != 2)
            return false;
        __sync_synchronize();
        snprintf(out, size, "PCALLED %lu %lu %08lX %lu\n", (unsigned long)s_pc.seq, (unsigned long)s_pcStatus,
                 (unsigned long)s_pcResult, (unsigned long)s_pcWhy);
        __sync_synchronize();
        s_pcState = 0;
        return true;
    }

    static void RunGate(void)
    {
        volatile u32 *mb = (volatile u32 *)kMbox;
        // Rien au-delà de +0x2F : 0x53BFB0 et plus ne sont pas libres (bloc d'apparence essayé là le
        // 01/12 : apparence cassée et plantage).
        mb[9] = kMagic;
        // +0x28 : place de création prêtée (0 = aucune). La mémoire du plugin (0x07…) ne s'écrit pas
        // par le RPC d'Azahar (régions permises : code, tas, tas linéaire) : rien n'est prêté.
        mb[10] = 0;
        if (*(volatile u32 *)kSite != kOrigBL)
            return; // porte du compagnon posée : c'est elle qui exécute les appels
        mb[7] = mb[7] + 1; // compteur des tours, comme la porte du compagnon (surveillance des gels)
        u32 flag = mb[0];
        if (flag != 1 && flag != 3)
        {
            if (flag == 0 && s_pcState == 1)
                RunPendingCall(); // appel de l'étape 3b, boîte libre
            return;
        }
        if (flag == 3)
        {
            u32 why = NotCalm();
            if (why != 0)
            {
                mb[11] = why;
                mb[0] = 4;
                s_refused = s_refused + 1;
                return;
            }
        }
        mb[11] = 0;
        mb[0] = 2;
        s_calls = s_calls + 1;
        u32 r = ((GameFn)mb[1])(mb[2], mb[3], mb[4], mb[5]);
        mb[6] = r;
        mb[0] = 0;
    }

    // Appelé par le jeu, dans son fil, à chaque tour de boucle, par LoopEntry. ATTENTION : avec
    // USE_LR_TO_RETURN, CTRPF ne garde PAS r0-r3 autour du rappel (HookManager.cpp) ; la fonction du
    // jeu reprend ensuite avec les registres laissés par le rappel (« mov r4, r0 » juste après). Essai
    // du 03/12 : un appel exécuté ici laissait son résultat dans r0, la boucle du jeu partait sur un
    // mauvais objet (personnages aux identifiants faux, puis gel). D'où les entrées en assembleur.
    extern "C" void LoopProbe_OnLoop(void);
    extern "C" void LoopProbe_OnLoad(void);

    extern "C" void LoopProbe_OnLoop(void)
    {
        s_count = s_count + 1;
        u16 zone = *(volatile u16 *)kZone;
        if (*(volatile u8 *)kBusy)
        {
            s_busy = s_busy + 1;
            s_calmAt = s_count;
        }
        if (zone != s_zone)
        {
            s_zone = zone;
            s_calmAt = s_count;
        }
        if (s_gate)
            RunGate();
    }

    // Appelé par le jeu à l'entrée de la fonction de chargement de carte, par LoadEntry.
    extern "C" void LoopProbe_OnLoad(void)
    {
        s_loads = s_loads + 1;
        s_loadAt = s_count;
    }

    // Entrées des détours : gardent r0-r3, r12, lr et d0-d7 (arguments de la fonction du jeu, que
    // le jeu attend intacts à la reprise) ; 88 octets poussés, la pile reste alignée sur 8.
    __attribute__((naked, target("arm"))) static void LoopEntry(void)
    {
        asm volatile(
            "push {r0-r3, r12, lr}\n"
            "vpush {d0-d7}\n"
            "bl LoopProbe_OnLoop\n"
            "vpop {d0-d7}\n"
            "pop {r0-r3, r12, lr}\n"
            "bx lr\n");
    }

    __attribute__((naked, target("arm"))) static void LoadEntry(void)
    {
        asm volatile(
            "push {r0-r3, r12, lr}\n"
            "vpush {d0-d7}\n"
            "bl LoopProbe_OnLoad\n"
            "vpop {d0-d7}\n"
            "pop {r0-r3, r12, lr}\n"
            "bx lr\n");
    }

    void Enable(void)
    {
        if (s_state != 0)
            return;
        s_w0 = *(volatile u32 *)kLoopFn;
        s_w1 = *(volatile u32 *)(kLoopFn + 4);
        // Le site d'appel doit être celui du jeu 1.0 : bl d'origine ou porte de Coop XY.
        u32 site = *(volatile u32 *)kSite;
        if (site != kOrigBL && site != kCaveBL)
        {
            s_state = -2;
            COOP_LOG("crochet: site inattendu %08lX", (unsigned long)site);
            return;
        }
        HookResult r = s_hook.Initialize(kLoopFn, (u32)LoopEntry).SetFlags(USE_LR_TO_RETURN | EXECUTE_OI_BEFORE_CB).Enable();
        if (r != HookResult::Success)
        {
            s_state = -1;
            COOP_LOG("crochet: refuse (%d), code %08lX %08lX", (int)r, (unsigned long)s_w0, (unsigned long)s_w1);
            return;
        }
        s_state = 1;
        COOP_LOG("crochet: pose, code %08lX %08lX", (unsigned long)s_w0, (unsigned long)s_w1);
    }

    void EnableGate(void)
    {
        Enable();
        if (s_state != 1 || s_loadState != 0)
            return;
        u32 a = *(volatile u32 *)kLoadFn, b = *(volatile u32 *)(kLoadFn + 4);
        if (a != 0xE92D5FF0 || b != 0xE1A06000)
        {
            s_loadState = -2; // pas le code relevé : pas de détour, pas de porte du plugin
            COOP_LOG("porte: chargement inattendu %08lX %08lX", (unsigned long)a, (unsigned long)b);
            return;
        }
        HookResult r = s_loadHook.Initialize(kLoadFn, (u32)LoadEntry).SetFlags(USE_LR_TO_RETURN | EXECUTE_OI_BEFORE_CB).Enable();
        if (r != HookResult::Success)
        {
            s_loadState = -1;
            COOP_LOG("porte: detour du chargement refuse (%d)", (int)r);
            return;
        }
        s_loadState = 1;
        s_gate = true;
        COOP_LOG("porte: prete");
    }

    bool Line(char *out, int size)
    {
        if (s_state == 0)
            return false;
        snprintf(out, size, "LOOPPROBE %d %lu %lu %08lX %08lX %d %lu %lu %lu %lu\n", s_state, (unsigned long)s_count,
                 (unsigned long)s_busy, (unsigned long)s_w0, (unsigned long)s_w1, s_loadState, (unsigned long)s_loads,
                 (unsigned long)(s_count - s_calmAt), (unsigned long)s_calls, (unsigned long)s_refused);
        return true;
    }
}
