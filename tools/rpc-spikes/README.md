# Outils des spikes 2 et 3 (RPC d'Azahar)

Scripts Python qui ont servi à trouver les adresses de Pokémon X/Y 1.0 et à valider le fantôme.
Ils parlent au serveur RPC d'Azahar 2127 (option « Enable RPC server », UDP 45987). Aucun fichier du jeu ici.

- `addresses.json` : table d'adresses par jeu et version (X 1.0 = Y 1.0).
- `azahar_rpc.py` : client RPC livré avec Azahar (GPL). `drv.py` : touches, stick, tactile, captures.
- `xy.py`, `memscan.py`, `ptrscan.py` : lecture de l'état, recherche par diff, chaînes de pointeurs.
- `live.py` : affichage en direct. `record.py` : enregistre une trajectoire (`traj/`).
- `ghost.py` : un PNJ rejoue une trajectoire. `follow.py` : le fantôme suit le joueur avec retard.
- `fake_friend.py` : simule le plugin d'un ami (envoie des `POS`) pour tester sans second jeu.

Dépendance : `numpy` (par exemple `uv run --with numpy python live.py`).

Le prototype réseau de l'étape 1 est en Go : `companion/cmd/rpcpilot` (voir `docs/PROTOCOLE.md`, lignes `POS` et `GHOST`).

    coop host            # ou coop join <lien>
    rpcpilot             # à côté d'Azahar, jeu lancé

Limites connues : le fantôme glisse (pas d'animation de marche), emprunte un PNJ de la carte, et n'a le
modèle du héros que si ce PNJ a été modifié au chargement (peu fiable par RPC, à faire par le plugin ou un patch de zone).
