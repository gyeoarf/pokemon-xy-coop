#include "SoulGuard.hpp"
#include "Log.hpp"
#include <CTRPluginFramework.hpp>
#include <cstdlib>
#include <cstring>

using namespace CTRPluginFramework;

namespace SoulGuard
{
    // Adresses (X 1.0, relevées au débogueur d'Azahar et au désassemblage par le Mac le 01/12).
    static const u32 kSetHP = 0x0014F930;   // SetHP(cœur, pv) : cœur+4 = bloc de stats chiffré
    static const u32 kGetHP = 0x00152FE0;   // GetHP(cœur) -> PV
    static const u32 kIsKO  = 0x004A16AC;   // EstKO(enveloppe) : cœur = [enveloppe+0xC] ; 1 si PV == 0
    // Deux premières instructions attendues (le détour n'est posé que si elles sont là).
    static const u32 kSetHPCode[2] = {0xE92D4070, 0xE1A04000}; // push {r4, r5, r6, lr} ; mov r4, r0
    static const u32 kGetHPCode[2] = {0xE92D4070, 0xE1A05000}; // push {r4, r5, r6, lr} ; mov r5, r0
    static const u32 kIsKOCode[2]  = {0xE92D4010, 0xE590000C}; // push {r4, lr} ; ldr r0, [r0, #0xc]
    // Équipe : 6 PK6 de 484 octets ; le bloc de stats d'un Pokémon de l'équipe est à PK + 0x158.
    static const u32 kParty = 0x08CE1CE8, kPKSize = 484, kStats = 0x158;

    static const int kMax = 32;
    static volatile u32 s_list[kMax];
    static volatile int s_count = 0;
    static volatile u32 s_refused[8];
    static volatile u32 s_refHead = 0, s_refTail = 0;
    static int s_state = 0;
    static Hook s_setHP, s_isKO;

    // EC du Pokémon de l'équipe dont le cœur est core (0 si ce n'est pas un Pokémon de l'équipe : copie
    // de combat, boîte... : jamais lu au-delà).
    static u32 PartyEC(u32 core)
    {
        if (core < 0x08000000 || core >= 0x10000000)
            return 0;
        u32 stats = *(volatile u32 *)(core + 4);
        if (stats < kParty + kStats)
            return 0;
        u32 off = stats - kStats - kParty;
        if (off % kPKSize != 0 || off / kPKSize >= 6)
            return 0;
        return *(volatile u32 *)(kParty + off);
    }

    static bool Guarded(u32 ec)
    {
        if (ec == 0)
            return false;
        int n = s_count;
        for (int i = 0; i < n && i < kMax; i++)
            if (s_list[i] == ec)
                return true;
        return false;
    }

    static u32 SetHPHook(u32 core, u32 hp)
    {
        u32 ec = s_count ? PartyEC(core) : 0;
        if (Guarded(ec))
        {
            u32 now = ((u32(*)(u32))kGetHP)(core) & 0xFFFF;
            if ((hp & 0xFFFF) > now)
            {
                u32 h = s_refHead;
                if (h - s_refTail < 8)
                {
                    s_refused[h % 8] = ec;
                    s_refHead = h + 1;
                }
                return 0; // hausse refusée : rien n'est écrit
            }
        }
        return HookContext::GetCurrent().OriginalFunction<u32>(core, hp);
    }

    static u32 IsKOHook(u32 env)
    {
        if (s_count && env >= 0x08000000 && env < 0x10000000 && Guarded(PartyEC(*(volatile u32 *)(env + 0xC))))
            return 1; // ne peut pas combattre
        return HookContext::GetCurrent().OriginalFunction<u32>(env);
    }

    static bool CodeIs(u32 addr, const u32 *want)
    {
        return *(volatile u32 *)addr == want[0] && *(volatile u32 *)(addr + 4) == want[1];
    }

    static void Install(void)
    {
        if (!CodeIs(kSetHP, kSetHPCode) || !CodeIs(kGetHP, kGetHPCode) || !CodeIs(kIsKO, kIsKOCode))
        {
            s_state = -1;
            COOP_LOG("soul link : code du jeu inattendu, detours non poses");
            return;
        }
        HookResult a = s_setHP.InitializeForMitm(kSetHP, (u32)SetHPHook).Enable();
        HookResult b = s_isKO.InitializeForMitm(kIsKO, (u32)IsKOHook).Enable();
        if (a != HookResult::Success || b != HookResult::Success)
        {
            s_setHP.Disable();
            s_isKO.Disable();
            s_state = -1;
            COOP_LOG("soul link : detours refuses (%d, %d)", (int)a, (int)b);
            return;
        }
        s_state = 1;
        COOP_LOG("soul link : detours poses (soin et combat)");
    }

    void SetList(const char *args)
    {
        u32 tmp[kMax];
        int n = 0;
        const char *p = args;
        while (*p && n < kMax)
        {
            while (*p == ' ')
                p++;
            if (!*p)
                break;
            char *end = nullptr;
            unsigned long v = strtoul(p, &end, 16);
            if (end == p)
                break;
            if (v)
                tmp[n++] = (u32)v;
            p = end;
        }
        // Liste écrite avant le compte quand elle grandit, compte d'abord quand elle rétrécit : un détour
        // qui lit en même temps ne voit jamais d'entrée non écrite.
        s_count = n < s_count ? n : s_count;
        for (int i = 0; i < n; i++)
            s_list[i] = tmp[i];
        s_count = n;
        if (n > 0 && s_state == 0)
            Install();
    }

    bool TakeRefused(u32 &ec)
    {
        u32 t = s_refTail;
        if (t == s_refHead)
            return false;
        ec = s_refused[t % 8];
        s_refTail = t + 1;
        return true;
    }

    int State(void) { return s_state; }
}
