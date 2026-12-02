// LinkState : état reçu du compagnon et traitement des lignes, sans dépendance à la 3DS.
// Compilé dans le plugin et dans les tests sur l'ordinateur (tests/plugin).
#pragma once
#include <cstdint>
#include <string>
#include <vector>

namespace LocalLink
{
    // Un Pokémon de l'équipe de l'ami, pour l'écran d'équipe (FMOND, FMONX).
    struct MonCard
    {
        bool        valid = false;
        int         species = 0, level = 0, hp = 0, hpMax = 0;
        int         gender = 2;         // 0 mâle, 1 femelle, 2 asexué
        bool        shiny = false, egg = false;
        std::string status;             // "", "KO", "PAR", "SOM"...
        std::string name;
        std::string detail;             // morceaux séparés par " | " (écran du haut)
        std::string icon;               // clé de l'image de l'icône (FMONI), vide si aucune
        // Textes rendus avec la police du jeu (FMONT), clés d'images : nom, sexe, « N. », niveau, PV,
        // « / », PV max, puis le détail de l'écran du haut (espèce si surnommé, nature, talent, objet,
        // quatre attaques). Vides si le compagnon n'a pas la police : le plugin écrit alors lui-même.
        enum { kName, kSex, kN, kLevel, kHp, kSlash, kHpMax, kSpecies, kNature, kAbility, kItem,
               kMove1, kMove2, kMove3, kMove4, kTexts };
        std::string text[kTexts];
    };

    // Champ de FMONT (« nom », « sexe », « n », « niv », « pv », « slash », « pvmax », « espece »,
    // « nature », « talent », « objet », « att1 » à « att4 ») -> indice, -1 sinon.
    int TextField(const char *name, size_t len);

    // État partagé, lu par le dessin (OSD) et écrit par le fil réseau.
    struct Snapshot
    {
        bool        connected = false;
        uint32_t         rttMs = 0;          // aller-retour plugin <-> compagnon
        uint32_t         linesIn = 0;
        uint32_t         linesOut = 0;
        std::string top;                // texte libre pour l'écran du haut (envoyé par le compagnon)
        std::string bottom;             // texte libre pour l'écran du bas
        bool        markVisible = false;// repère de l'ami (écran du bas, coordonnées écran)
        int         markX = 0, markY = 0;
        std::string markLabel;
        std::string lastError;
        // Étape 2
        bool        near = false;       // l'ami est juste devant le joueur (NEAR), A ouvre le menu du joueur
        std::string nearName;
        std::vector<std::string> chat;  // derniers messages (CHAT), 6 au plus
        int         teamCount = -1;     // équipe de l'ami (FTEAM/FMON), -1 = pas reçue
        std::string team[6];
        MonCard     cards[6];           // même équipe, en champs (écran d'équipe 0.8)
        // Soul Link (SL/SLL) : page envoyée toute prête par le compagnon
        std::vector<std::string> soul;
        // Textes rendus avec la police du jeu pour le menu A et l'invite (UITXT <id> <clé>).
        enum { kTitle, kTeam, kMessages, kEmotes, kTrade, kSoulLink, kFriend, kKeyA, kWhere, kUiTexts };
        std::string uiText[kUiTexts];
        // Panneau de lieu (TOPI <clé ligne 1> [<clé ligne 2>]) ; topSeq change avec le texte.
        std::string topLine[2];
        uint32_t    topSeq = 0;
        // Notifications au style du jeu : NOTE <clé> annonce l'image du texte de la ligne NOTIFY qui suit.
        std::string noteKey;
        static constexpr int kToasts = 3;
        std::string toast[kToasts];     // clés des dernières notifications affichées, la plus récente en 0
        uint32_t    toastSeq = 0;       // nombre de notifications reçues (le dessin date chacune)
    };
    // Ajoute une notification rendue (clé d'image) en tête de la liste.
    void PushToast(Snapshot &s, const std::string &key);
    // Identifiant de UITXT (« titre », « equipe »...) -> indice, -1 sinon.
    int UiTextId(const char *name, size_t len);

    // Applique une ligne reçue du compagnon (sans '\n'). pingSeq/pingSentAt/now : mesure du PONG (ms).
    // Renvoie le texte à notifier en jeu (ligne NOTIFY), vide sinon.
    std::string ApplyLine(Snapshot &s, const char *line, uint32_t pingSeq, uint64_t pingSentAt, uint64_t now);

    // Découpe le texte du panneau du bas aux « | » : au plus maxLines lignes de maxChars caractères.
    std::vector<std::string> WrapPanel(const std::string &src, size_t maxChars, int maxLines);
}
