// MiniSoc : couche socket minimale qui parle directement au service soc:U.
//
// Pourquoi pas socInit() de libctru ? Le plugin tourne DANS le processus du jeu.
// Si le jeu a déjà initialisé soc:U pour ce processus, socInit() échoue
// (ResultAlreadyInitialized) et n'enregistre pas le périphérique « soc: »,
// donc socket()/connect() de libctru deviennent inutilisables.
// Dans Azahar, l'initialisation est mémorisée par PID : tant que le PID est
// initialisé (par le jeu ou par nous), les appels marchent. On ignore donc
// l'erreur « déjà initialisé » et on envoie les commandes IPC nous-mêmes.
// Formats IPC repris de libctru (licence zlib), source :
// libctru/source/services/soc/soc_{init,socket,connect,fcntl,recvfrom,sendto}.c
#pragma once
#include <3ds.h>

namespace MiniSoc
{
    // Codes d'erreur 3DS (valeurs négatives renvoyées par soc:U)
    constexpr int kEAGAIN = -6;

    // Ouvre la session soc:U et initialise le processus si besoin.
    // Renvoie 0 si utilisable (y compris « déjà initialisé par le jeu »).
    Result  Init(void);
    void    Exit(void);
    bool    IsReady(void);

    // Renvoie un descripteur >= 0, ou un code d'erreur < 0.
    int     TcpSocket(void);
    // ip au format hôte (ex. 0x7F000001 pour 127.0.0.1), port au format hôte
    int     Connect(int fd, u32 ip, u16 port);
    int     SetNonBlocking(int fd, bool enable);
    // > 0 : octets lus ; 0 : connexion fermée ; < 0 : erreur (kEAGAIN = rien à lire)
    int     Recv(int fd, void *buf, u32 len);
    int     Send(int fd, const void *buf, u32 len);
    int     Close(int fd);
}
