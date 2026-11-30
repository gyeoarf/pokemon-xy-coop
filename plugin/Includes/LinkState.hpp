// LinkState : état reçu du compagnon et traitement des lignes, sans dépendance à la 3DS.
// Compilé dans le plugin et dans les tests sur l'ordinateur (tests/plugin).
#pragma once
#include <cstdint>
#include <string>
#include <vector>

namespace LocalLink
{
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
        // Soul Link (SL/SLL) : page envoyée toute prête par le compagnon
        std::vector<std::string> soul;
    };

    // Applique une ligne reçue du compagnon (sans '\n'). pingSeq/pingSentAt/now : mesure du PONG (ms).
    // Renvoie le texte à notifier en jeu (ligne NOTIFY), vide sinon.
    std::string ApplyLine(Snapshot &s, const char *line, uint32_t pingSeq, uint64_t pingSentAt, uint64_t now);

    // Découpe le texte du panneau du bas aux « | » : au plus maxLines lignes de maxChars caractères.
    std::vector<std::string> WrapPanel(const std::string &src, size_t maxChars, int maxLines);
}
