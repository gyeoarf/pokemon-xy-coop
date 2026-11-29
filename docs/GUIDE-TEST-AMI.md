ESSAYER LE MOD COOP POKÉMON X/Y AVEC UN AMI
============================================

Version de test 0.2 (prototype de l'étape 1). Deux joueurs, chacun sur son ordinateur
(Windows ou Mac), chacun avec son propre jeu. L'un « héberge » et crée un lien, l'autre
« rejoint » en collant ce lien. Quand vous êtes sur la même carte du jeu, un personnage de
la carte reproduit les déplacements de l'autre joueur.

Durée de la préparation : 10 à 15 minutes la première fois, 1 minute ensuite.


1. CE QU'IL FAUT (CHACUN DE SON CÔTÉ)
-------------------------------------

- L'émulateur Azahar, gratuit : https://azahar-emu.org (testé avec la version 2127).
- Votre propre copie de Pokémon X ou Pokémon Y, version 1.0, décryptée (fichier .3ds,
  .cci ou .cxi tiré de votre cartouche). Le mod ne contient aucun fichier du jeu et
  n'en fournit pas : ne vous échangez jamais vos jeux. X et Y peuvent jouer ensemble.
- Le dossier « coop » qui correspond à votre ordinateur :
    - Windows : coop-xy-windows.zip
    - Mac avec puce Apple (M1, M2, M3, M4…) : coop-xy-macos-apple.zip
    - Mac Intel : coop-xy-macos-intel.zip
  (Sur Mac : menu Pomme > À propos de ce Mac. « Puce Apple » ou « Processeur Intel ».)
- Une connexion internet. Aucun compte à créer, aucun port à ouvrir sur la box.


2. RÉGLER AZAHAR (UNE SEULE FOIS)
---------------------------------

a) Ajouter le jeu : ouvrez Azahar, double-cliquez dans la liste vide et choisissez le
   dossier qui contient votre jeu, ou utilisez « File > Load File… ».

b) Activer le serveur RPC (c'est par là que le mod lit et déplace les personnages) :
   - Windows : menu « Emulation > Configure… », onglet « Debug ».
   - Mac : menu « Azahar > Settings… » (ou « Preferences… »), onglet « Debug ».
   Cochez « Enable RPC server », puis OK. Redémarrez Azahar si le jeu était lancé.

c) Ne lancez qu'un seul Azahar à la fois sur l'ordinateur.

d) Si vous avez installé le plugin 3GX du mod (dossier « luma/plugins »), décochez
   « Enable 3GX plugin loader » (onglet « System ») pour ce test : il n'est pas encore prêt
   et gênerait le compagnon.

e) Conseillé : faites une copie de votre sauvegarde avant le test (clic droit sur le jeu
   dans la liste > « Open » > « Save Data Location », copiez le dossier ailleurs). Voir la
   section 6 pour la raison.


3. PRÉPARER LE PROGRAMME « COOP » (UNE SEULE FOIS)
--------------------------------------------------

Décompressez le zip où vous voulez (le Bureau, par exemple).

- Windows : double-cliquez sur coop.exe. Si un écran bleu « Windows a protégé votre
  ordinateur » apparaît : « Informations complémentaires » > « Exécuter quand même ».
  (Le programme n'est pas signé, c'est normal pour un projet perso.)

- Mac : double-cliquez sur « coop ». La première fois, macOS refuse de l'ouvrir
  (« Apple n'a pas pu vérifier… ») : cliquez sur OK, ouvrez Réglages Système >
  Confidentialité et sécurité, descendez jusqu'à « coop a été bloqué » et cliquez sur
  « Ouvrir quand même », puis confirmez. Ensuite le double-clic suffit.
  Autre méthode, dans le Terminal :  xattr -dr com.apple.quarantine  (puis glissez le
  dossier coop dans la fenêtre du Terminal et appuyez sur Entrée).

Au premier lancement, le programme télécharge tout seul « cloudflared » (un outil gratuit
de Cloudflare, environ 40 Mo) pour créer le lien. Ça ne se fait qu'une fois.


4. JOUER : L'HÔTE (CELUI QUI CRÉE LE LIEN)
------------------------------------------

1. Lancez Azahar, lancez Pokémon X ou Y, chargez votre partie et marchez dans le jeu.
2. Double-cliquez sur coop. Tapez 1 (Héberger) puis Entrée, puis votre nom et Entrée.
3. Après 10 à 30 secondes, une ligne apparaît :
       ===> Lien à envoyer à votre ami :  https://quelque-chose.trycloudflare.com
   Copiez ce lien et envoyez-le à votre ami (Discord, SMS…).
   Windows : sélectionnez le lien à la souris puis clic droit (ou Ctrl+C).
   Mac : sélectionnez-le puis Cmd+C.
4. Laissez la fenêtre ouverte pendant toute la partie. La fermer arrête la partie.

Vous devez voir, dans la fenêtre :
       [jeu] jeu 0004000000055D00 trouvé dans Azahar     (55E00 pour Y)
       [jeu] carte chargée : joueur en 0, fantôme = emplacement 3 (modèle …)
   puis, quand l'ami arrive :  « … a rejoint la partie ».

Le lien change à chaque lancement : renvoyez le nouveau lien à chaque partie.


5. JOUER : L'INVITÉ (CELUI QUI REÇOIT LE LIEN)
----------------------------------------------

1. Lancez Azahar et votre jeu, comme l'hôte.
2. Double-cliquez sur coop. Tapez 2 (Rejoindre), collez le lien reçu, Entrée, puis votre
   nom et Entrée.
   Windows : clic droit dans la fenêtre pour coller. Mac : Cmd+V.
3. Vous devez voir « connecté (1 joueur(s) déjà là) » et « [jeu] jeu … trouvé dans Azahar ».


6. CE QUI SE PASSE EN JEU, ET LES LIMITES CONNUES
-------------------------------------------------

- Allez tous les deux sur la même carte (par exemple Vaniville, la ville de départ, ou la
  même route). Un personnage de la carte (souvent un passant) se met alors à suivre les
  déplacements de votre ami, avec un léger retard (environ 0,2 s plus le réseau).
- Il « glisse » : il n'a pas encore d'animation de marche.
- C'est un personnage emprunté à la carte, pas encore le héros de votre ami. Sur une carte
  sans personnage (certaines maisons), l'ami n'apparaît pas. La fenêtre dit alors
  « aucun personnage à emprunter ici ».
- Si vous n'êtes pas sur la même carte, rien ne s'affiche. C'est voulu.
- Pas encore de repère ni de texte dans le jeu : ils viendront avec le plugin.
- Discussion : tapez un message dans la fenêtre coop puis Entrée, il s'affiche chez l'ami.
- Sauvegarde : le jeu peut enregistrer le personnage emprunté là où il se trouve. Évitez
  de sauvegarder pendant le test, ou gardez la copie faite à l'étape 2e.
- Vélo et rollers : pas testés.


7. SI ÇA NE MARCHE PAS
----------------------

« pas de réponse du serveur RPC d'Azahar »
    Azahar n'est pas lancé, ou « Enable RPC server » n'est pas coché (étape 2b).
« Pokémon X ou Y n'est pas lancé dans Azahar »
    Lancez le jeu. Le programme réessaie tout seul toutes les 2 secondes.
« joueur introuvable depuis 20 s »
    Vous êtes encore à l'écran titre, ou votre jeu est en version 1.5 (mise à jour
    installée dans Azahar). Seule la 1.0 marche pour l'instant.
« cloudflared n'a pas donné de lien » ou l'invité n'arrive pas à se connecter
    Un pare-feu (école, entreprise) bloque peut-être Cloudflare. Essayez un autre réseau,
    ou le mode direct avec Tailscale (gratuit) : installez Tailscale chez vous deux,
    l'hôte lance dans un terminal  coop host -direct  et donne son adresse Tailscale
    (100.x.y.z), que l'invité colle à la place du lien.
Azahar refuse d'ouvrir le jeu (« encrypted » / chiffré)
    Votre copie n'est pas décryptée. Refaites-la décryptée avec GodMode9 sur votre 3DS,
    ou demandez à Thomas.
La fenêtre se ferme aussitôt
    Lancez-la depuis un terminal pour lire le message : Windows, tapez cmd dans le menu
    Démarrer, glissez coop.exe dans la fenêtre, Entrée. Mac : glissez coop dans le Terminal.

Pour signaler un problème : envoyez à Thomas une capture de la fenêtre coop.


8. CE QUI A ÉTÉ VÉRIFIÉ OU NON (29/11/2026)
-------------------------------------------

Vérifié :
- Le transport : le lien Cloudflare entre Windows et macOS, 30 minutes sans perte ni
  coupure, 56 à 60 ms d'aller-retour.
- Toute la chaîne avec un jeu simulé (même mémoire que X/Y 1.0, sans le vrai jeu), à
  travers le vrai tunnel entre Windows et macOS : le fantôme suit l'ami.
- Dans le vrai jeu, sur le Mac de Thomas : lecture de la position et fantôme qui suit des
  positions reçues par le réseau local (un seul jeu, ami simulé).

Pas encore vérifié :
- Deux vrais jeux sur deux ordinateurs en même temps : c'est ce test.
- Azahar sous Windows avec le vrai jeu.
- Les versions du jeu d'autres régions que l'Europe (probablement identiques, non vérifié).
