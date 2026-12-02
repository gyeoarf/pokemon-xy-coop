// Tests sur l'ordinateur du traitement des lignes du compagnon par le plugin (plugin/Sources/LinkState.cpp).
//   g++ -std=c++17 -Wall -Iplugin/Includes plugin/Sources/LinkState.cpp tests/plugin/link_test.cpp -o link_test && ./link_test
#include "LinkState.hpp"
#include <cstdio>
#include <string>

using namespace LocalLink;
static int fails = 0;
#define CHECK(c) do { if (!(c)) { std::printf("ECHEC ligne %d : %s\n", __LINE__, #c); fails++; } } while (0)

static std::string L(Snapshot &s, const char *line) { return ApplyLine(s, line, 7, 1000, 1042); }

int main()
{
    Snapshot s;
    CHECK(L(s, "PONG 7").empty() && s.rttMs == 42);
    L(s, "PONG 6");
    CHECK(s.rttMs == 42); // ancien ping : ignoré
    L(s, "TOP Lea : Route 2");
    CHECK(s.top == "Lea : Route 2");
    L(s, "MARK 12 34 Lea");
    CHECK(s.markVisible && s.markX == 12 && s.markY == 34 && s.markLabel == "Lea");
    L(s, "MARK -");
    CHECK(!s.markVisible);
    CHECK(L(s, "NOTIFY Bonjour") == "Bonjour");

    // Discussion : 6 dernières lignes seulement.
    for (int i = 0; i < 9; i++)
        L(s, ("CHAT m" + std::to_string(i)).c_str());
    CHECK(s.chat.size() == 6 && s.chat.front() == "m3" && s.chat.back() == "m8");

    L(s, "NEAR 1 Lea");
    CHECK(s.near && s.nearName == "Lea");
    L(s, "NEAR 0");
    CHECK(!s.near && s.nearName.empty());
    L(s, "NEAR 1"); // sans nom
    CHECK(s.near && s.nearName.empty());

    // Équipe : bornes, index hors limites ignorés, remise à zéro par FTEAM.
    CHECK(s.teamCount == -1);
    L(s, "FTEAM 9");
    CHECK(s.teamCount == 6);
    L(s, "FMON 0 Grenousse N12");
    L(s, "FMON 6 hors limite");
    L(s, "FMON -1 hors limite");
    L(s, "FMON 2");
    CHECK(s.team[0] == "Grenousse N12" && s.team[2].empty());
    L(s, "FTEAM 0");
    CHECK(s.teamCount == 0 && s.team[0].empty());
    L(s, "FTEAM -3");
    CHECK(s.teamCount == 0);

    // Écran d'équipe : champs FMOND et détail FMONX, remis à zéro par FTEAM.
    L(s, "FTEAM 2");
    L(s, "FMONX 0 Feunnec | N. 6   PV 21 / 21 | - Griffe");
    L(s, "FMOND 0 653 6 21 21 0 - 0 0 Feunnec");
    L(s, "FMOND 1 661 3 0 14 1 KO 1 0 Passe rouge");
    CHECK(s.cards[0].valid && s.cards[0].species == 653 && s.cards[0].level == 6 && s.cards[0].hp == 21);
    CHECK(s.cards[0].gender == 0 && s.cards[0].status.empty() && s.cards[0].name == "Feunnec");
    CHECK(s.cards[0].detail == "Feunnec | N. 6   PV 21 / 21 | - Griffe"); // détail gardé quand FMOND arrive après
    CHECK(s.cards[1].status == "KO" && s.cards[1].shiny && s.cards[1].gender == 1 && s.cards[1].name == "Passe rouge");
    L(s, "FMONI 0 icon:812");
    L(s, "FMONI 2 icon:1");  // emplacement vide : ignoré
    L(s, "FMONI 7 icon:1");
    CHECK(s.cards[0].icon == "icon:812" && s.cards[2].icon.empty());
    L(s, "FMONT 0 nom txt:19:0:466575");
    L(s, "FMONT 0 pvmax txt:16:1:3231");
    L(s, "FMONT 0 att4 txt:15:0:4a6574");
    L(s, "FMONT 0 att5 txt:15:0:4a6574"); // quatre attaques au plus
    CHECK(s.cards[0].text[MonCard::kMove4] == "txt:15:0:4a6574");
    L(s, "FMONT 0 inconnu txt:x");
    L(s, "FMONT 0 niv");          // sans clé
    L(s, "FMONT 3 nom txt:y");    // emplacement vide
    CHECK(s.cards[0].text[MonCard::kName] == "txt:19:0:466575" && s.cards[0].text[MonCard::kHpMax] == "txt:16:1:3231");
    CHECK(s.cards[0].text[MonCard::kLevel].empty() && s.cards[3].text[MonCard::kName].empty());
    L(s, "FMOND 0 653 6 20 21 0 - 0 0 Feunnec");
    CHECK(s.cards[0].icon.empty() && s.cards[0].text[MonCard::kName].empty()); // FMONI/FMONT suivent toujours FMOND
    L(s, "FMOND 9 1 1 1 1 0 - 0 0 hors limite");
    L(s, "FMOND 2 1 2"); // tronquée
    L(s, "FMOND x");
    L(s, "FMONX 7 hors limite");
    CHECK(!s.cards[2].valid);
    L(s, "FTEAM 1");
    CHECK(!s.cards[0].valid && s.cards[0].detail.empty());

    // Soul Link : SL fixe le nombre de lignes (24 au plus), SLL hors limites ignorée.
    L(s, "SL 2");
    L(s, "SLL 0 Run 30/11 : 1 lien(s)");
    L(s, "SLL 1 Route 2 : vivant | Moi Chenipan, Lea Aspicot");
    L(s, "SLL 2 de trop");
    L(s, "SLL x pas un nombre");
    CHECK(s.soul.size() == 2 && s.soul[1] == "Route 2 : vivant | Moi Chenipan, Lea Aspicot");
    L(s, "SL 500");
    CHECK(s.soul.size() == 24 && s.soul[0].empty());
    L(s, "SL -1");
    CHECK(s.soul.empty());
    L(s, "SLL 0 sans page");
    CHECK(s.soul.empty());

    // Lignes inconnues ou vides : rien ne casse.
    L(s, "");
    L(s, "GHOST 5 1 2 3 0 2");
    L(s, "SLX");
    CHECK(s.linesIn > 0);

    // Panneau du bas : découpe aux « | », 52 caractères, 4 lignes au plus.
    auto w = WrapPanel("Lea : Grenousse N12 34/34 | Passerouge N8 20/20 | Chenipan N3 KO", 52, 4);
    CHECK(w.size() == 2 && w[0] == "Lea : Grenousse N12 34/34 | Passerouge N8 20/20" && w[1] == "Chenipan N3 KO");
    w = WrapPanel(std::string(80, 'x'), 52, 4);
    CHECK(w.size() == 1 && w[0].size() == 52);
    std::string many;
    for (int i = 0; i < 10; i++)
        many += (i ? " | " : "") + std::string(30, 'a' + i);
    CHECK(WrapPanel(many, 52, 4).size() == 4);
    CHECK(WrapPanel("", 52, 4).empty());

    // Menu A et panneau de lieu avec la police du jeu.
    L(s, "UITXT equipe txt:15:0:abc");
    L(s, "UITXT ami txt:19:0:4c6561");
    L(s, "UITXT inconnu x");
    L(s, "UITXT titre");
    L(s, "UITXT touche txt:15:0:41");
    CHECK(s.uiText[Snapshot::kKeyA] == "txt:15:0:41");
    L(s, "NOTE txt:15:0:6869");
    CHECK(s.noteKey == "txt:15:0:6869");
    PushToast(s, "a");
    PushToast(s, "b");
    CHECK(s.toast[0] == "b" && s.toast[1] == "a" && s.toast[2].empty() && s.toastSeq == 2);
    L(s, "UITXT lieu txt:15:0:4d");
    CHECK(s.uiText[Snapshot::kWhere] == "txt:15:0:4d");
    CHECK(s.uiText[Snapshot::kTeam] == "txt:15:0:abc" && s.uiText[Snapshot::kFriend] == "txt:19:0:4c6561");
    CHECK(s.uiText[Snapshot::kTitle].empty());
    uint32_t q = s.topSeq;
    L(s, "TOPI txt:19:0:a txt:15:0:b");
    CHECK(s.topLine[0] == "txt:19:0:a" && s.topLine[1] == "txt:15:0:b" && s.topSeq == q + 1);
    L(s, "TOPI txt:19:0:a txt:15:0:b");
    CHECK(s.topSeq == q + 1); // même texte : le panneau ne redescend pas
    L(s, "TOPI txt:19:0:c");
    CHECK(s.topLine[0] == "txt:19:0:c" && s.topLine[1].empty() && s.topSeq == q + 2);

    if (fails)
        return 1;
    std::printf("plugin : traitement des lignes du compagnon OK\n");
    return 0;
}
