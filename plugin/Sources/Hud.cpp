// Dessin par-dessus le jeu, sur les deux écrans (spike 1).
// Écran du haut : panneau de lieu du jeu quand l'état de l'ami change, invite A devant l'ami. Écran du bas : repère de l'ami, panneau
// détaillé seulement si on le demande dans le menu (replié par défaut).
#include "Hud.hpp"
#include "GameUi.hpp"
#include "MenuLayout.hpp"
#include "LocalLink.hpp"
#include "Log.hpp"
#include <3ds.h>
#include <CTRPluginFramework.hpp>
#include <algorithm>
#include <cstdio>
#include <cstring>
#include <string>

using namespace CTRPluginFramework;

namespace Hud
{
    bool enabled = true;
    bool details = false;
    bool suspended = false;

    // Police de Screen::Draw : 6 px de large, 10 px de haut.
    static constexpr int kCharW = 6;

    static uint64_t NowMs(void) { return svcGetSystemTick() / CPU_TICKS_PER_MSEC; }

    // Ligne d'état de repli (police du plugin), dans le coin haut DROIT : le jeu place ses bulles de
    // dialogue en haut à gauche (vu à Quenelles).
    static void StatusLine(const Screen &s, const char *text, bool ok)
    {
        char line[64];
        snprintf(line, sizeof(line), "%s", text);
        int len = (int)strlen(line);
        int w = len * kCharW + 10, x = 400 - w - 4;
        GameUi::Begin(s, x, 3, w, 14);
        GameUi::RoundRect(s, x, 3, w, 14, 5, Color(24, 32, 40));
        GameUi::FillRect(s, x + 3, 7, 3, 6, ok ? Color::LimeGreen : Color::Orange); // témoin d'état
        GameUi::End();
        s.Draw(line, x + 8, 5, Color::White, Color(0, 0, 0, 0));
    }

    // Panneau de lieu du jeu (place_name.bclyt, relevé le 30/11) : panel00 (version sombre, texte blanc)
    // 128 x 64 dessiné deux fois sur 256 x 64, une fois tel quel et une fois en miroir ; centre en
    // x = 120 de l'écran du haut (il dépasse de 8 px à gauche), haut collé au haut de l'écran. Il
    // descend, reste quelques secondes et remonte. Ligne 1 (nom de l'ami) 19 px, ligne 2 (son lieu)
    // 15 px, centrées sur le panneau. Faux si les images manquent (le compagnon n'a pas le jeu).
    static bool PlaceBanner(const Screen &s, const LocalLink::Snapshot &st, uint64_t now)
    {
        static uint32_t seenSeq = 0;
        static uint64_t since = 0;
        auto panel = GameUi::Ui("panel00");
        if (!panel || st.topLine[0].empty() || !LocalLink::GetImage(st.topLine[0]))
            return false;
        if (st.topSeq != seenSeq)
        {
            seenSeq = st.topSeq;
            since = now;
        }
        int dy = MenuLayout::BannerOffset((unsigned)(now - since > 100000 ? 100000 : now - since));
        if (dy <= -MenuLayout::kBannerH)
            return true;
        // Quel bord de la texture est le bout du panneau ? Celui dont la colonne est la plus transparente :
        // il va à l'extérieur, le miroir se fait au milieu.
        static const Image *seen = nullptr;
        static bool outerLeft = true;
        if (seen != panel.get())
        {
            seen = panel.get();
            int a0 = 0, a1 = 0;
            for (int y = 0; y < panel->h; y++)
            {
                a0 += panel->At(0, y)[3];
                a1 += panel->At(panel->w - 1, y)[3];
            }
            outerLeft = a0 <= a1;
        }
        const int x0 = 120 - 128, half = 128;
        GameUi::Begin(s, x0, dy, 2 * half, MenuLayout::kBannerH);
        GameUi::Blit(s, *panel, x0, dy, half, MenuLayout::kBannerH, 255, nullptr, !outerLeft, false);
        GameUi::Blit(s, *panel, x0 + half, dy, half, MenuLayout::kBannerH, 255, nullptr, outerLeft, false);
        if (st.topLine[1].empty())
            GameUi::Text(s, st.topLine[0], 120, dy + 38, 1);
        else
        {
            GameUi::Text(s, st.topLine[0], 120, dy + 26, 1);
            GameUi::Text(s, st.topLine[1], 120, dy + 42, 1);
        }
        GameUi::End();
        return true;
    }

    // Invite devant l'ami, en bas à droite : fenêtre des choix du jeu (list_menu : menu_win_lu pour les
    // 4 coins), curseur à gauche à cheval sur le bord, touche A et nom de l'ami en noir. Faux si les
    // images manquent.
    static bool NearPrompt(const Screen &s, const LocalLink::Snapshot &st)
    {
        static const Color kBlack(0, 0, 0), kKey(64, 64, 72);
        auto corner = GameUi::Ui("menu_win_lu");
        const std::string &name = st.uiText[LocalLink::Snapshot::kFriend];
        int nw = GameUi::TextWidth(name);
        if (!corner || nw == 0)
            return false;
        const int keyW = 18, h = 2 * corner->h > 40 ? 2 * corner->h : 40;
        auto cursor = GameUi::Ui("cursor");
        int w = 16 + keyW + 6 + nw + 16;
        if (w < 2 * corner->w) w = 2 * corner->w;
        int x = 400 - w - 4, y = 240 - h - 4, cy = y + h / 2;
        GameUi::Begin(s, x - 20, std::min(y, cy - 15), w + 20, std::max(h, 30));
        GameUi::Frame(s, *corner, nullptr, x, y, w, h);
        if (cursor) // list_menu : curseur 30 x 30 centré 5 px à gauche du bord de la fenêtre
            GameUi::Blit(s, *cursor, x - 20, cy - 15, 30, 30);
        int px = x + 16;
        GameUi::RoundRect(s, px, cy - keyW / 2, keyW, keyW, keyW / 2, kKey);
        bool key = GameUi::Text(s, st.uiText[LocalLink::Snapshot::kKeyA], px + keyW / 2, cy, 1) > 0;
        GameUi::Text(s, name, px + keyW + 6, cy, 0, &kBlack);
        GameUi::End();
        if (!key)
            s.Draw("A", px + keyW / 2 - 3, cy - 5, Color::White, Color(0, 0, 0, 0));
        return true;
    }

    // Notifications (« Coop XY est prêt », « Lea a rejoint la partie », messages) dans la fenêtre des
    // choix du jeu (menu_win_lu, coins réduits à 16 px), texte noir, en bas à droite de l'écran du haut,
    // empilées vers le haut au-dessus de l'invite A ; chacune reste 3 s (1 s de plus par ligne) : le jeu
    // tombe à 20 images/s tant qu'un dessin du plugin est à l'écran (mesuré sur le Mac le 02/12).
    static void Toasts(const Screen &s, const LocalLink::Snapshot &st, uint64_t now, int bottom)
    {
        static const Color kBlack(0, 0, 0);
        static constexpr int kN = LocalLink::Snapshot::kToasts, kShowMs = 3000, kCorner = 16, kH = 32;
        static uint32_t seen = 0;
        static uint64_t at[kN] = {};
        if (st.toastSeq != seen)
        {
            uint32_t n = st.toastSeq - seen;
            seen = st.toastSeq;
            for (int i = kN - 1; i >= 0; i--)
                at[i] = (uint32_t)i < n ? now : at[i - (int)n];
        }
        auto corner = GameUi::Ui("menu_win_lu");
        int y = bottom;
        int budget = 5; // lignes au plus à l'écran : les plus anciennes notifications attendent leur tour
        for (int i = 0; i < kN; i++)
        {
            if (st.toast[i].empty() || now - at[i] >= (uint64_t)(kShowMs + 3000) || !corner)
                continue;
            // Une à trois lignes (clés séparées par une espace) ; un peu plus longtemps à l'écran.
            static constexpr int kLines = 3;
            std::string line[kLines];
            int n = 0;
            for (size_t a = 0; a < st.toast[i].size() && n < kLines;)
            {
                size_t b = st.toast[i].find(' ', a);
                if (b == std::string::npos) b = st.toast[i].size();
                line[n++] = st.toast[i].substr(a, b - a);
                a = b + 1;
            }
            if (n == 0 || now - at[i] >= (uint64_t)(kShowMs + 1000 * (n - 1)))
                continue;
            if (n > budget)
                break;
            budget -= n;
            int tw = 0;
            for (int k = 0; k < n; k++)
                tw = std::max(tw, GameUi::TextWidth(line[k]));
            if (tw == 0)
                continue;
            int w = tw + 2 * kCorner, h = kH + (n - 1) * 16;
            y -= h + 2;
            int x = 400 - w - 4;
            GameUi::Begin(s, x, y, w, h);
            GameUi::Frame(s, *corner, nullptr, x, y, w, h, nullptr, kCorner);
            for (int k = 0; k < n; k++)
                GameUi::Text(s, line[k], x + kCorner, y + 16 + 16 * k, 0, &kBlack);
            GameUi::End();
        }
    }

    // En combat ? Mot du genre de combat (relevé du Mac le 30/11, X et Y 1.0, adresse fixe) : 0x3D1 hors
    // combat, 0x100 sauvage, 0x102 dresseur ; les autres genres (horde…) sont supposés en 0x1xx. Lu
    // directement dans le jeu : marche aussi sans le compagnon.
    static bool InBattle(void)
    {
        constexpr u32 kModeAddr = 0x08D03400;
        if (!Process::CheckAddress(kModeAddr, MEMPERM_READ))
            return false;
        u16 v = *(volatile u16 *)kModeAddr;
        return (v & 0xFF00) == 0x100;
    }

    static void DrawTop(const Screen &s, const LocalLink::Snapshot &st)
    {
        // L'état ne reste pas affiché : il apparaît quand il change, puis s'efface (un petit témoin
        // orange reste seulement si le compagnon est absent).
        static std::string lastState;
        static uint64_t stateSince = 0;
        uint64_t now = NowMs();
        std::string state = !st.connected ? std::string("Coop : lancez Coop XY")
                          : !st.top.empty() ? st.top : std::string("Coop : en ligne");
        // Pas de ligne d'état ni de témoin pendant un combat : ils recouvraient la barre de PV de
        // l'adversaire (haut à droite). Un état changé pendant le combat s'affiche à la fin.
        static bool wasBattle = false, changedInBattle = false;
        bool battle = InBattle();
        if (state != lastState)
        {
            lastState = state;
            stateSince = now;
            changedInBattle = battle;
        }
        if (wasBattle && !battle && changedInBattle)
        {
            stateSince = now;
            changedInBattle = false;
        }
        wasBattle = battle;
        bool fresh = now - stateSince < 6000;
        // Rien de permanent à l'écran : dans Azahar, le moindre pixel dessiné par le plugin oblige
        // l'émulateur à relire toute l'image du jeu depuis la carte graphique, et le jeu passe de 30 à
        // 20 images/s tant que ça dure (relevé du Mac le 02/12). Plus de témoin orange permanent quand
        // le compagnon est absent : la ligne d'état s'affiche 6 s, le menu Select donne l'état.
        if (battle)
        {
        }
        else if (!st.connected)
        {
            if (fresh)
                StatusLine(s, state.c_str(), false);
        }
        else if (!PlaceBanner(s, st, now) && fresh)
            StatusLine(s, state.c_str(), true);

        // L'ami est juste devant : invite de la touche A, en bas à droite, pendant 3 s seulement (même
        // raison : elle restait à l'écran tant que les deux joueurs se faisaient face, à 20 images/s).
        // Elle revient quand on s'éloigne puis revient devant l'ami ; A ouvre le menu dans tous les cas.
        static constexpr uint64_t kPromptMs = 3000;
        static bool wasNear = false;
        static uint64_t nearSince = 0;
        if (st.near && !wasNear)
            nearSince = now;
        wasNear = st.near;
        bool showNear = st.near && !battle && now - nearSince < kPromptMs;
        int bottom = 240 - 2;
        bool prompt = showNear && NearPrompt(s, st);
        if (prompt)
        {
            auto corner = GameUi::Ui("menu_win_lu");
            bottom = 240 - 4 - (corner && 2 * corner->h > 40 ? 2 * corner->h : 40) - 2;
        }
        else if (showNear)
            bottom = 240 - 21; // invite de repli
        Toasts(s, st, now, bottom);
        if (showNear && !prompt)
        {
            char hint[64];
            snprintf(hint, sizeof(hint), "A : %s", st.nearName.empty() ? "l'ami" : st.nearName.c_str());
            int hw = (int)strlen(hint) * kCharW + 10;
            GameUi::RoundRect(s, 400 - hw - 4, 240 - 19, hw, 15, 5, Color(24, 32, 40));
            s.Draw(hint, 400 - hw + 1, 240 - 16, Color::Yellow, Color(0, 0, 0, 0));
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
        const std::string &src = !st.bottom.empty() ? st.bottom
                               : (!st.connected ? st.lastError : st.bottom);
        std::vector<std::string> lines = LocalLink::WrapPanel(src, kMaxChars, kMaxLines);
        int n = (int)lines.size();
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
        if (!enabled || suspended)
            return false;
        LocalLink::Snapshot st = LocalLink::Get();
        if (screen.IsTop)
            DrawTop(screen, st);
        else
            DrawBottom(screen, st);
        return true;
    }
}
