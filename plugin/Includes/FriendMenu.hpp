#pragma once
namespace FriendMenu
{
    // Menu A devant l'ami, dessiné sur l'écran du bas avec les images du menu d'un joueur du PSS
    // (lues dans la ROM du joueur par le compagnon). Met le jeu en pause jusqu'au choix ou à B.
    // Renvoie le bouton choisi (MenuLayout::kTeam... kSoulLink), -1 pour fermer.
    int Show(void);
}
