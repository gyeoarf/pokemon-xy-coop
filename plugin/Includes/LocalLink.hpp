// LocalLink : lien entre le plugin (dans le jeu) et le compagnon (programme sur l'ordinateur).
// Le plugin se connecte en TCP à 127.0.0.1:47810. Sous Azahar, soc:U utilise les sockets
// de l'ordinateur : 127.0.0.1 vu du jeu = la boucle locale de l'ordinateur.
// Protocole texte, une commande par ligne (voir docs/PROTOCOLE.md, section « lien local »).
#pragma once
#include <3ds.h>
#include <string>
#include <vector>
#include <memory>
#include "ImageStore.hpp"
#include "LinkState.hpp"

namespace LocalLink
{
    constexpr u16 kPort = 47810;
    constexpr int kProtocolVersion = 1;

    void        Start(void);
    void        Stop(void);
    Snapshot    Get(void);

    // Envoie une ligne au compagnon (sans '\n'). Ignoré si non connecté.
    void        SendLine(const std::string &line);

    // Image envoyée par le compagnon (lignes IMG…), ou nullptr. L'image ne change plus une fois rendue.
    std::shared_ptr<const Image> GetImage(const std::string &key);
}
