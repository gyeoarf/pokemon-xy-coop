# Test d'Azahar « presque réel », sans ROM

Ce que vérifie le workflow `azahar-reel` (Windows et macOS, runners GitHub) avec le **vrai Azahar**
(dernière version publiée) et le **vrai plugin** du dépôt, mais une petite appli homebrew à la place
de Pokémon (aucun fichier du jeu) :

1. Azahar démarre en rendu logiciel avec un réglage minimal (`qt-config.ini` : serveur RPC,
   chargeur de plugins, journal du plugin).
2. Le plugin 3GX se charge dans l'appli de test et se relie au compagnon (`HELLO`, `PING` chaque seconde).
3. Le serveur RPC d'Azahar répond au pilote du compagnon (il répond « Pokémon X ou Y n'est pas lancé »,
   ce qui prouve que le RPC marche ; la lecture de la mémoire du vrai jeu, elle, n'est vérifiable qu'avec la ROM).

Ce qui n'est **pas** vérifiable ainsi : le dessin du plugin (CTRPF s'accroche à du code présent seulement
dans les vrais jeux) et tout ce qui dépend de la mémoire de Pokémon.

`appli-test/` : appli 3DS minimale (libctru). `sdk_irq.s` reprend la forme d'un appel système du SDK
(21 instructions d'un appel `RegisterInterruptRelayQueue`) pour que CTRPluginFramework accepte de
démarrer hors d'un vrai jeu. Le plugin de ce test est compilé avec `AllowHomebrewLoad: true` ;
celui des paquets joueurs ne l'est pas.
