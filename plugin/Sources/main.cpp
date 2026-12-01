// Plugin 3GX du mod coop Pokémon X/Y (spike 1).
// - dessine par-dessus le jeu sur les deux écrans (Hud.cpp)
// - parle au compagnon local par TCP 127.0.0.1:47810 (LocalLink.cpp)
// - envoie la position du stylet au compagnon (démo de bout en bout sans adresse mémoire du jeu)
#include <3ds.h>
#include <CTRPluginFramework.hpp>
#include <cstdio>
#include <string>
#include <vector>
#include "Hud.hpp"
#include "TeamScreen.hpp"
#include "FriendMenu.hpp"
#include "MenuLayout.hpp"
#include "LocalLink.hpp"
#include "Log.hpp"

namespace CTRPluginFramework
{
    void PatchProcess(FwkSettings &settings)
    {
        // Laisse le jeu démarrer avant d'afficher quoi que ce soit.
        settings.WaitTimeToBoot = Seconds(3);
        // Par défaut, CTRPF s'accroche à svcMapMemoryBlock pour réutiliser la mémoire HID du jeu
        // et s'arrête (abort) si ce crochet n'a pas pu être posé : constaté sous Azahar avec
        // l'appli de test. On utilise donc notre propre accès HID. [H] à revoir si les touches
        // posent problème dans Pokémon.
        settings.UseGameHidMemory = false;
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

    // ---- Étape 2 : menu du joueur (A devant le personnage de l'ami) ----

    struct EmoteDef { const char *id; const char *label; };
    static const EmoteDef kEmotes[] = {
        {"salut", "Coucou"}, {"bravo", "Bravo"}, {"merci", "Merci"}, {"oui", "Oui"}, {"non", "Non"},
        {"attends", "Attends-moi"}, {"suis", "Suis-moi"}, {"rire", "Rire"}, {"gg", "Bien joue"}, {"aide", "A l'aide"},
    };

    static std::string FriendName(const LocalLink::Snapshot &st)
    {
        return st.nearName.empty() ? std::string("l'ami") : st.nearName;
    }

    static void ShowTeam(void)
    {
        LocalLink::Snapshot st = LocalLink::Get();
        std::string text;
        if (st.teamCount < 0)
            text = "Equipe pas encore recue.";
        else if (st.teamCount == 0)
            text = "Aucun Pokemon.";
        for (int i = 0; i < st.teamCount; i++)
            text += st.team[i] + "\n";
        MessageBox("Equipe de " + FriendName(st), text)();
    }

    static void ShowMessages(void)
    {
        LocalLink::Snapshot st = LocalLink::Get();
        std::string text;
        for (const auto &l : st.chat)
            text += l + "\n";
        if (text.empty())
            text = "Aucun message. Ecrivez dans la fenetre coop sur l'ordinateur.";
        MessageBox("Messages", text)();
    }

    static void ChooseEmote(void)
    {
        std::vector<std::string> opts;
        for (const auto &e : kEmotes)
            opts.push_back(e.label);
        Keyboard kb("Emote a envoyer :", opts);
        int r = kb.Open();
        if (r >= 0 && r < (int)opts.size())
            LocalLink::SendLine(std::string("EMOTE ") + kEmotes[r].id);
    }

    // Page Soul Link : registre du run (calculé par le compagnon), et « rencontre ratée ici ».
    static void ShowSoulLink(void)
    {
        LocalLink::Snapshot st = LocalLink::Get();
        std::vector<std::string> opts = st.soul;
        if (opts.empty())
            opts.push_back("Pas encore recu de Coop XY.");
        int miss = (int)opts.size();
        opts.push_back("> Rencontre ratee ici");
        opts.push_back("> Fermer");
        Keyboard kb("Soul Link", opts);
        if (kb.Open() != miss)
            return;
        if (MessageBox("Soul Link",
                "Premiere rencontre de cette zone ratee\n(K.O., fuite) ? Le lien de ce lieu sera\nrompu chez vous deux.",
                DialogType::DialogYesNo)())
            LocalLink::SendLine("SLMISS");
    }

    static void TradeHelp(void)
    {
        MessageBox("Echanger / combattre",
            "1. Fenetre Azahar, menu Multiplayer :\n"
            "   l'hote : Create Room, type Unlisted ;\n"
            "   l'ami : Direct Connect to Room\n"
            "   (adresse donnee par coop).\n"
            "2. Dans le jeu : ecran du bas, Passants,\n"
            "   touchez votre ami : Combat ou Echange\n"
            "   (Echange : 2 Pokemon au moins).")();
    }

    // Menu A devant l'ami : écran au style du jeu (FriendMenu), puis la page choisie.
    static void PlayerMenu(void)
    {
        switch (FriendMenu::Show())
        {
            case MenuLayout::kTeam: TeamScreen::Show(); break;
            case MenuLayout::kMessages: ShowMessages(); break;
            case MenuLayout::kEmotes: ChooseEmote(); break;
            case MenuLayout::kTrade: TradeHelp(); break;
            case MenuLayout::kSoulLink: ShowSoulLink(); break;
            default: break;
        }
    }

    // Chaque image : si l'ami est juste devant et qu'on appuie sur A, ouvre le menu du joueur.
    // Le fantôme est hors de la grille du jeu : le jeu n'a rien à faire de cet appui.
    static void NearWatch(MenuEntry *)
    {
        // Après fermeture du menu, l'appui sur A qui l'a fermé ne doit pas le rouvrir.
        static u64 quietUntil = 0;
        u64 now = svcGetSystemTick() / CPU_TICKS_PER_MSEC;
        if (now < quietUntil || !Controller::IsKeyPressed(Key::A))
            return;
        if (LocalLink::Get().near)
        {
            Hud::suspended = true; // pas de dessin du plugin par-dessus les fenêtres (scintillement)
            PlayerMenu();
            Hud::suspended = false;
            quietUntil = svcGetSystemTick() / CPU_TICKS_PER_MSEC + 500;
        }
    }

    int main(void)
    {
        PluginMenu *menu = new PluginMenu("Coop XY", 0, 1, 0,
            "Mod coop Pokemon X/Y - prototype.\nOuvrir ce menu : touche Select.");
        menu->SynchronizeWithFrame(true);

        MenuEntry *hud = new MenuEntry("Afficher le HUD coop", nullptr,
            [](MenuEntry *) { Hud::enabled = !Hud::enabled; },
            "Active ou masque le dessin par-dessus le jeu.");
        MenuEntry *details = new MenuEntry("Panneau du bas detaille", nullptr,
            [](MenuEntry *) { Hud::details = !Hud::details; },
            "Affiche l'etat du reseau en haut de l'ecran du bas. Replie par defaut.");
        MenuEntry *touch = new MenuEntry("Partager le stylet", TouchRelay,
            "Envoie la position du stylet a l'ami (demo du repere). Desactive par defaut.");

        MenuEntry *nearMenu = new MenuEntry("Menu du joueur (A devant l'ami)", NearWatch,
            "Touche A devant le personnage de l'ami : equipe, messages, emotes, Soul Link.");
        // Pokemon qui suit : cache ou montre (Coop XY garde le reglage et previent en jeu).
        MenuEntry *follow = new MenuEntry("Pokemon qui suit : cacher / montrer", nullptr,
            [](MenuEntry *) { LocalLink::SendLine("FOLLOWTOGGLE"); },
            "Cache votre Pokemon qui vous suit, ou le fait revenir.\nLe reglage est garde pour les prochaines parties.");
        MenuFolder *coop = new MenuFolder("Ami", "Acces direct, sans aller voir l'ami.");
        *coop += new MenuEntry("Voir son equipe", nullptr, [](MenuEntry *) { TeamScreen::Show(); });
        *coop += new MenuEntry("Voir son equipe (texte)", nullptr, [](MenuEntry *) { ShowTeam(); },
            "Ancienne page en texte, si l'ecran d'equipe pose probleme.");
        *coop += new MenuEntry("Messages", nullptr, [](MenuEntry *) { ShowMessages(); });
        *coop += new MenuEntry("Envoyer une emote", nullptr, [](MenuEntry *) { ChooseEmote(); });
        *coop += new MenuEntry("Soul Link", nullptr, [](MenuEntry *) { ShowSoulLink(); },
            "Liens du run, Pokemon a mettre au PC, rencontre ratee.");

        *menu += nearMenu;
        *menu += follow;
        *menu += coop;
        *menu += hud;
        *menu += details;
        *menu += touch;

        nearMenu->Enable();
        COOP_LOG("plugin demarre, titre %016llX", Process::GetTitleID());
        LocalLink::Start();
        OSD::Run(Hud::Draw);
        OSD::Notify("Coop XY charge");

        menu->Run();

        delete menu;
        return 0;
    }
}
