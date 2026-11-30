// LocalLink : lien entre le plugin (dans le jeu) et le compagnon (programme sur l'ordinateur).
// Le plugin se connecte en TCP à 127.0.0.1:47810. Sous Azahar, soc:U utilise les sockets
// de l'ordinateur : 127.0.0.1 vu du jeu = la boucle locale de l'ordinateur.
// Protocole texte, une commande par ligne (voir docs/PROTOCOLE.md, section « lien local »).
#pragma once
#include <3ds.h>
#include <string>
#include <vector>

namespace LocalLink
{
    constexpr u16 kPort = 47810;
    constexpr int kProtocolVersion = 1;

    // État partagé, lu par le dessin (OSD) et écrit par le fil réseau.
    struct Snapshot
    {
        bool        connected = false;
        u32         rttMs = 0;          // aller-retour plugin <-> compagnon
        u32         linesIn = 0;
        u32         linesOut = 0;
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

    void        Start(void);
    void        Stop(void);
    Snapshot    Get(void);

    // Envoie une ligne au compagnon (sans '\n'). Ignoré si non connecté.
    void        SendLine(const std::string &line);
}
