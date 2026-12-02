ESSAYER LE MOD COOP POKÉMON X/Y AVEC UN AMI
============================================

Version 0.9.33 (bêta). Pour commencer : LISEZMOI.txt, à côté de Coop XY (une page). Ce fichier-ci est l'aide détaillée.
Vu dans le vrai jeu : les combats par le salon, le Soul Link automatique (captures, K.O. en combat,
rencontre ratée, capture envoyée au PC, lien rompu annoncé, blocage à 0 PV gardé après sauvegarde),
le randomiseur (Pokémon sauvages, dresseurs, starters, CT, objets), l'écran d'équipe de l'ami, et une
partie entre deux ordinateurs éloignés (Mac et Windows, kit 0.9.4). Pas encore vu : un échange.
Deux joueurs, chacun sur son ordinateur
(Windows ou Mac), chacun avec son propre jeu. L'un « héberge » et crée un lien, l'autre
« rejoint » en collant ce lien. Quand vous êtes sur la même carte du jeu, le héros de
l'autre joueur apparaît et reproduit ses déplacements.

EN CAS DE PROBLÈME (plantage, amis qui ne se voient plus)
--------------------------------------------------------
Envoyez à l'organisateur, sans relancer Azahar avant si possible :
- depuis 0.9.34, si le jeu s'est figé : le bandeau de la fenêtre « Ouvrir le dossier » montre le
  dossier « rapports » ; envoyez les fichiers gel-….txt et trace-coop.txt ;
- le journal de Coop XY : journal-coop.txt (partie en cours) et journal-coop-avant.txt (partie
  d'avant), dans %AppData%\pokemon-xy-coop (Windows) ou ~/Library/Application Support/pokemon-xy-coop
  (Mac) ;
- le journal d'Azahar : azahar_log.txt et azahar_log.old.txt, dans %AppData%\Azahar\log (Windows) ou
  ~/Library/Application Support/Azahar/log (Mac).

NOUVEAU DANS LE KIT 0.9.33
--------------------------
- Plus fluide : les messages du mod (ami arrivé ou parti, Soul Link, discussion) s'affichent dans la
  fenêtre Coop XY, plus dans le jeu : tout dessin du mod à l'écran fait tomber le jeu à 20 images par
  seconde dans Azahar. Pour les revoir en jeu : COOP_MESSAGES=jeu (Soul Link et discussion) ou tous.
- Plus de personnage du jeu (vendeur, rivale…) qui prend la place de l'ami quand il arrive sur la
  carte : s'il ne peut pas être affiché tout de suite, il apparaît un peu plus tard.
- Pokémon qui suivent : le bouton de la fenêtre passe de « tous » à « le vôtre caché » puis « aucun »
  (plus aucun Pokémon qui suit, ni le vôtre ni ceux des amis).
- Soul Link : une rencontre avant votre toute première Poké Ball (avant le tuto de capture) ne compte
  pas, le lieu reste libre. Plus de Poké Ball après en avoir eu : la rencontre compte quand même.
- « Arrêter ce Soul Link » est dans « Plus », à confirmer d'un second clic.
- Équipe de l'ami (menu A) : écran du haut refait avec les images du jeu, bouton retour du jeu en bas.

NOUVEAU DANS LE KIT 0.9.32 (pas publié seul, compris dans 0.9.33)
-----------------------------------------------------------------
- Windows : plus d'invite de commandes (fenêtre noire) qui s'ouvre toute seule chaque seconde.
- Un petit « i » à côté de « Régler pour moi » explique ce que fait le bouton.
- Soul Link : seul l'organisateur le commence, le recommence ou le reprend d'un fichier, et choisit
  le hasard ; tout s'applique chez les amis. Chacun peut l'arrêter.
- Hasard : tout est coché par défaut sauf les légendaires.
- Après la pose (ou le retrait) d'un tirage au hasard, un bandeau « relancez le jeu » reste dans la
  fenêtre de chaque joueur jusqu'à ce que le jeu soit relancé dans Azahar (Emulation > Stop, puis
  relancer). Sans relance, le hasard ne s'applique pas.

NOUVEAU DANS LE KIT 0.9.31
--------------------------
- Jusqu'à 4 joueurs : chacun voit tous les autres (et leur Pokémon qui suit), le menu A s'ouvre
  devant n'importe lequel, le Soul Link lie un Pokémon de chaque joueur par lieu. Vu sur le Mac à
  3 et à 4 (Mac seulement, pas encore sous Windows). Limite : sur une même carte, un seul ami de
  l'autre sexe que vous a sa vraie tenue ; un second apparaît avec votre personnage jusqu'au
  prochain changement de carte.
- Soul Link commencé en cours de partie : l'équipe déjà en main est liée quand c'est possible, mais
  jamais mise à 0 PV (un second Pokémon du même lieu ou un doublon reste utilisable, « hors lien »).
- « Arrêter » un Soul Link aléatoire remet le jeu normal (relancez le jeu dans Azahar).
- Garder un Soul Link : bouton « ⋯ » de la carte Soul Link, « Garder ce Soul Link dans un fichier »
  (un fichier pour le reprendre, un résumé .txt à lire), puis « Reprendre un Soul Link gardé ».
  Pour jouer avec quelqu'un d'autre entre-temps : Garder, Arrêter (vous étant tous connectés),
  puis plus tard Reprendre.

NOUVEAU DEPUIS LE KIT 0.9.8 : SOUL LINK AUTOMATIQUE ET RANDOMISEUR
------------------------------------------------------------------
Faites une copie de votre sauvegarde avant (voir plus bas). Le plus simple : dans la fenêtre Coop XY,
une fois la partie lancée, carte « Soul Link » : « Commencer un Soul Link » ouvre les choix (« Au hasard :
rien / pareil pour les deux / chacun le sien », valable pour tout ce qui est tiré ; puis quoi tirer :
Pokémon sauvages, dresseurs, starters et gifts, objets, CT ; espèces ; règles ; résumé ; un petit « i » au
survol explique chaque choix), puis « Commencer avec <ami> ». Les dresseurs peuvent être tirés sans
toucher aux Pokémon sauvages (option « sans-sauvages » en commande). « Recommencer » remplace un Soul Link en cours, après une
seconde confirmation. La carte montre les paires liées, lieu par lieu : votre Pokémon et celui de l'ami avec
leur icône (lue dans votre jeu), en vie, en attente ou perdus et ceux qui ne combattent plus. Au lancement suivant, un Soul Link déjà commencé est en pause : rien n'est noté ni mis à 0 PV tant que
vous n'avez pas cliqué « Reprendre » (ou « Arrêter », en deux clics, pour vous deux) : un vieux run
d'essai oublié ne touche donc pas à votre équipe. Les rencontres ratées (fuite, K.O.) sont notées seules ;
le bouton « ⋯ » garde deux secours : noter une rencontre ratée à la main, revenir au jeu normal.
Les annonces s'affichent aussi en jeu, dans les fenêtres du jeu (jusqu'à trois lignes).

Même version pour les deux : l'hôte refuse un ami dont le kit n'a pas la même version (bandeau rouge
dans la fenêtre, à partir du kit 0.9.20). X avec Y est permis. Le jeu doit être en version 1.0 : une
mise à jour installée dans Azahar est signalée par un bandeau rouge.

Pokémon qui suit : le premier Pokémon de l'équipe marche derrière vous, en 3D. Il faut avoir donné le
jeu à coop (étape « Votre jeu » de la fenêtre). La vingtaine d'espèces qui ont un modèle de carte dans
le jeu l'utilisent ; tous les autres Pokémon prennent leur modèle de combat, converti une fois depuis
VOTRE jeu par la fenêtre au premier lancement (environ 275 Mo dans le dossier load/mods d'Azahar,
quelques minutes ; « coop suiveurs preparer » et « coop suiveurs retirer » en secours). Trop de modèles
chargés sur une même carte figent le jeu : coop n'en charge plus au-delà d'une limite, et le nouveau
Pokémon de tête revient au prochain passage de porte. Pour couper les modèles convertis : variable
COOP_SUIVEURS_CONVERTIS=0 ; pour couper le Pokémon qui suit : COOP_SUIVEUR=0.

Cacher son Pokémon qui suit, à tout moment et sans relancer : dans le jeu, menu Coop (touche Select) >
« Pokemon qui suit : cacher / montrer » ; ou dans la fenêtre Coop XY, un clic sur la pastille
« Pokémon qui suit ». Le réglage est gardé pour les parties suivantes.

Le Pokémon qui suit votre ami marche aussi derrière son personnage, chez vous, quand vous êtes sur la
même carte : même espèce et même forme que sa tête d'équipe, caché quand il surfe ou monte un Pokémon,
et quand il a caché le sien. Ses modèles viennent de VOTRE jeu (même préparation que le vôtre). Sur une
carte déjà chargée de modèles, il peut ne pas apparaître avant le prochain changement de zone : le
journal de coop le dit.

Les mêmes réglages en commandes, dans la zone de discussion (secours) :
  /soullink nouveau                              Soul Link normal
  /soullink nouveau aleatoire                    + Pokémon sauvages tirés au hasard, les mêmes pour
                                                 vous deux (même entre X et Y)
  /soullink nouveau aleatoire-chacun             + tirés au hasard, différents pour chacun
Options à ajouter après aleatoire (dans n'importe quel ordre) :
  base / stade       formes de base seulement / même stade d'évolution que le Pokémon d'origine
  legendaires        légendaires possibles dans les hautes herbes
  dresseurs          Pokémon des dresseurs tirés (niveaux gardés)
  starters           starters (formes de base qui évoluent deux fois), dons et Pokémon fixes
                     (sauf Xerneas et Yveltal)
  ct                 l'attaque de chaque CT (les CS ne changent pas)
  apprenants         qui peut apprendre chaque CT (chaque Pokémon garde autant de CT)
  apprenants-famille pareil, mais une évolution garde les CT de la forme d'avant
  talents            talents tirés (talent caché compris ; un Pokémon à un seul talent en garde un seul)
  talents-famille    pareil, mais une évolution garde les talents de sa forme de base
  attaques           attaques apprises par niveau tirées, aux mêmes niveaux (la première fait des dégâts)
  fixes-inchanges    avec starters : légendaires fixes (Mewtwo, Zygarde, oiseaux…) laissés tels quels
  fixes-legendaires  avec starters : légendaires fixes remplacés par d'autres légendaires
  megas-gardees      avec dresseurs : les Pokémon qui méga-évoluent (Cornélia, Dianthéa…) restent eux-mêmes
  megas-echange      avec dresseurs : remplacés par un autre Pokémon qui méga-évolue, avec sa gemme
  objets             objets au sol et cachés mélangés (CT et objets rares à leur place)
  sans-sauvages      Pokémon sauvages du jeu (seuls les autres choix sont tirés)
  sans-doublons      retire la clause doublons ; dons-au-lieu : les dons comptent pour le lieu
  paires-avertissement  (sans aleatoire aussi) message quand un Pokémon de votre équipe n'a pas son
                     partenaire dans l'équipe de l'ami
  paires-strictes    pareil, et après 30 s il ne combat plus (0 PV pour l'instant) ; ses PV lui sont
                     rendus au retour du partenaire. Par défaut : paires libres.
Exemple : /soullink nouveau aleatoire stade dresseurs starters ct apprenants-famille objets
Avec aleatoire, coop fabrique les fichiers à partir de votre propre jeu et les pose dans le dossier
d'Azahar : fermez le jeu dans Azahar et relancez-le quand coop le dit. Pour revenir au jeu normal :
« coop randomiser retirer » dans un terminal.

Ensuite tout est automatique :
  - au début d'un combat sauvage, une notification dit si c'est la rencontre qui compte pour ce lieu ;
  - capture notée (même avec l'équipe pleine, Pokémon envoyé au PC) ; fuite ou K.O. sans capture :
    rencontre ratée notée toute seule (sinon /soullink rate) ;
  - un K.O. en combat casse le lien ; après le combat, chacun voit son Pokémon de ce lien mis à 0 PV
    (blocage, jamais pendant un combat, jamais votre dernier Pokémon valide ; COOP_SOULLINK_BLOQUER=0
    avant de lancer coop pour ne pas le faire) ;
  - capture d'un seul côté : « en attente », utilisable ; bloquée si l'ami rate la sienne ;
  - dons (starter, fossile, œuf) : lien « Don » à part ; chromatique : toujours gardé, hors lien ;
  - équipe entière K.O. ou dernier Pokémon valide perdu : fin du run annoncée aux deux,
    « /soullink continuer » pour poursuivre.
/soullink affiche le registre ; la page Soul Link du menu de l'ami (A devant lui) aussi.
Pas encore vu dans le vrai jeu : un dresseur à plusieurs Pokémon, une horde, un run complet à deux.
N'utilisez pas le randomiseur d'une version plus ancienne que 0.9.18 (il pouvait figer le jeu à
l'entrée de certaines zones, comme la forêt de Neuvartault).

Nouveau dans la 0.9.9 (pas encore vu à l'écran) : si l'un de vous joue en accéléré, les pas du
personnage de l'ami suivent sa vitesse (plus de pieds qui glissent) ; notifications longues sur deux
lignes ; carte d'un Pokémon K.O. teintée de rouge et PV « 60 / 120 » mieux espacés.

Nouveau dans la 0.9.8 (vu à l'écran sur le Mac, pas encore essayé par un joueur) : le menu qui
s'ouvre avec A devant l'ami est dessiné comme le menu d'un joueur du jeu (images et couleurs lues
dans votre jeu : fond jaune, boutons ronds, flèche de retour ; croix, A, B ou stylet). En haut de
l'écran, le panneau de lieu du jeu descend quand l'ami change de carte, avec son nom et son lieu,
puis remonte : la ligne « Coop : … » ne reste plus affichée. Devant l'ami, une petite fenêtre du
jeu indique « Ⓐ » et son nom. Les notifications (« Coop XY est prêt », arrivée de l'ami,
messages) s'affichent aussi dans une fenêtre du jeu, en bas à droite, 5 s chacune. Sans le fichier
du jeu donné à coop, dessin simple de repli.

Nouveau dans la 0.9.7 (pas encore essayé par un joueur) : une fenêtre « Coop XY » qui guide
l'installation (réglages d'Azahar cochés pour vous, plugin installé, jeu vérifié et copie corrigée
si Azahar le dit « chiffré ») et la partie (lien à copier, journal, discussion). Les mêmes
vérifications existent dans le programme coop : « coop installer » et « coop verifier-jeu ».
Aussi en 0.9.7 (vérifié dans le jeu sur le Mac) : un ami de l'autre sexe apparaît avec son vrai
personnage (garçon chez une fille et inversement), plus avec l'apparence de votre héros.

Nouveau dans la 0.9.6 (pas encore vu à l'écran) : « N. » du niveau écrit avec la police du jeu.

Nouveau dans la 0.9.4 (vu à l'écran) : chiffres du niveau et des PV avec la petite police des
chiffres du jeu, superposables au vrai écran.

Nouveau dans la 0.9.3 (vu à l'écran) : nom et sexe avec la police de VOTRE jeu, identiques au jeu ;
curseur : crochets rouges pleins et épais, collés à la carte.

Nouveau dans la 0.9.2 : symbole du sexe à la taille du jeu (vu à l'écran), curseur arrondi.

Nouveau dans la 0.9 :
- L'équipe de l'ami s'affiche comme votre propre équipe dans le jeu : mêmes cartes, socles, fond,
  barre de PV, pastilles de statut et icônes des Pokémon, aux mêmes places. Ces images sont lues
  au lancement de coop dans VOTRE fichier du jeu (celui que coop a retenu) et envoyées seulement à
  votre plugin : rien n'est copié ailleurs. Sans fichier du jeu retenu, l'écran garde un dessin
  de remplacement.
- En haut : le détail du Pokémon choisi et son icône en grand.
- Correction : le menu A s'ouvre aussi quand l'ami est au-dessus de vous.

Nouveau dans la 0.8.1 :
- Noms des espèces et des natures corrigés (la 0.8 lisait le mauvais fichier du jeu et affichait
  des numéros). coop relit tout seul votre fichier du jeu au lancement.

Nouveau dans la 0.8 :
- « Voir son équipe » (A devant l'ami, ou Select > Ami) ouvre un écran façon écran Pokémon du
  jeu : les 6 Pokémon de l'ami en cartes sur l'écran du bas (niveau, sexe, barre de PV,
  statut), et le détail du Pokémon choisi en haut (nature, talent, objet, attaques). Croix
  directionnelle ou stylet pour choisir, B pour fermer. Le jeu est en pause pendant ce temps.
- Plus de scintillement de l'écran du haut quand on ouvre l'équipe de l'ami.
- L'équipe de l'ami se met à jour plus vite (toutes les demi-secondes).
- Les noms des attaques, talents et objets sont lus dans VOTRE jeu, dans sa langue : coop
  relit une fois le fichier du jeu retenu (ou le redemande s'il ne l'a pas).
- Les icônes des Pokémon ne sont pas encore là (une pastille avec l'initiale les remplace).

Nouveau dans la 0.7.1 :
- coop host / coop join lancés directement demandent aussi le fichier du jeu s'il manque une
  table (avant, seul le menu le faisait), et retiennent ce fichier pour les versions suivantes.
- Blocage automatique (option expérimentale, voir section 7) : jamais le dernier Pokémon
  valide, et le blocage n'est plus compté comme un K.O.
- Échanges et combats : réglages d'Azahar corrigés (salon « Unlisted », voir section 7).

Nouveau dans la 0.7 :
- Soul Link (début de l'étape 3, voir section 7) : une fois le run créé, chaque capture et
  chaque K.O. sont notés tout seuls. Quand un lien casse, vous êtes prévenus tous les deux
  en jeu, avec le Pokémon à mettre au PC. Nouvelle page « Soul Link » dans le menu de l'ami
  (A devant lui, ou Select > Ami). Le jeu lui-même n'est pas modifié : c'est vous qui rangez
  au PC les Pokémon signalés.
- Échanges et combats : si internet coupe quelques secondes pendant un échange, le lien
  se refait tout seul sans vous sortir du salon d'Azahar (vérifié par les tests avec le vrai
  salon d'Azahar, pas encore dans le jeu).
- Si vous aviez déjà donné votre fichier du jeu à la 0.6, coop le redemande une fois (il y lit
  en plus le lieu de chaque carte, pour le Soul Link).

Déjà dans la 0.6 (kit vérifié) :
- Avec le plugin (étape 2c) : debout juste devant le héros de l'ami, tournez-vous vers lui
  et appuyez sur A. Un menu s'ouvre : voir son équipe (niveau, PV, nature, attaques),
  messages, emotes (Coucou, Bravo, Merci...), échanges (bientôt). Voir section 7.
- Emotes depuis la fenêtre coop : /salut, /bravo, /merci... (/aide donne la liste).
- Nom du lieu où est l'ami (« Lea : Route 2 »), dans la langue de VOTRE jeu. Au premier
  lancement, coop vous demande une seule fois votre fichier du jeu (.3ds) : glissez-le dans
  la fenêtre puis Entrée. Il y lit seulement les noms des lieux ; rien n'est copié ni envoyé.
  Entrée seule pour passer (les lieux s'affichent alors « zone N »).
- Après une coupure d'internet, tout revient seul : le héros de l'ami réapparaît et les
  messages envoyés pendant la coupure arrivent.
- Vrai personnage de l'ami (sa tenue, sa coiffure) si vous jouez tous les deux le même sexe
  (vérifié entre deux garçons). Entre un garçon et une fille, le jeu ne sait pas encore
  afficher l'autre héros : l'ami garde alors l'apparence du vôtre.

Déjà dans la 0.5 (n'utilisez plus les versions 0.3 et 0.4) :
- Correctif important : si votre héros est une fille, l'apparition de l'ami figeait très
  probablement le jeu. L'ami prend maintenant l'apparence de votre propre héros (voir 7).
- Correctif : après avoir relancé le jeu (ou rechargé la partie) pendant que coop tourne,
  le héros de l'ami restait bloqué et ne suivait plus. C'est corrigé.
- Avec le plugin (étape 2c), le panneau du bas montre l'équipe de l'ami (nom, niveau, PV,
  « KO »), mise à jour toutes les 3 secondes, même pendant un combat.

Durée de la préparation : 10 à 15 minutes la première fois, 1 minute ensuite.


1. CE QU'IL FAUT (CHACUN DE SON CÔTÉ)
-------------------------------------

- L'émulateur Azahar, gratuit : https://azahar-emu.org (testé avec la version 2127). Sous Windows,
  prenez la variante « msvc » (fichier .zip ou installateur dont le nom contient msvc) : c'est celle
  que vérifie le test automatique avec le vrai Azahar (2127.0.1).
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

Les menus d'Azahar sont en anglais. Chemins vérifiés dans le code d'Azahar (novembre 2026,
même interface que la version 2127).

a) Ajouter le jeu
   Ouvrez Azahar. Dans la grande liste vide, double-cliquez sur « Double-click to add a new
   folder to the application list » et choisissez le dossier où se trouve votre jeu. Il
   apparaît dans la liste. (Ou bien : menu « File > Load File… » pour ouvrir le fichier
   directement.)

b) Activer le serveur RPC (c'est par là que le mod lit votre position et déplace l'ami)
   Important : la case est grisée tant qu'un jeu tourne. Si un jeu est lancé, arrêtez-le
   d'abord (menu « Emulation > Stop »).
   Ouvrez la fenêtre de réglages généraux :
   - Windows : menu « Emulation » (en haut) > « Configure… ».
   - Mac : menu « Azahar » (en haut à gauche, à côté de la pomme) > « Settings… »
     (« Preferences… » sur les anciens macOS). Raccourci : Cmd + virgule.
   (Pas « Configure Current Application… » : la case n'y figure pas.)
   Cliquez sur l'onglet « Debug » (le 11e onglet, après « Camera »).
   Dans le cadre « Miscellaneous », en bas, cochez « Enable RPC server ». Cliquez sur OK.
   Le réglage est gardé : à faire une seule fois.
   Le mod ne parle au jeu que sur votre propre ordinateur (port 45987, jamais ouvert vers
   internet). Ne cochez rien d'autre dans cet onglet.

c) Optionnel : la ligne d'état coop dans le jeu (plugin 3GX)
   Sans le plugin, tout marche : l'ami apparaît quand même. Le plugin ajoute une petite
   ligne en haut à droite de l'écran du haut, par exemple « Lea : sur la meme carte » ou
   « Lea : Route 1 » quand vous êtes sur des cartes différentes. Vérifié dans le vrai jeu
   sur Mac. Sous Windows, vérifié seulement sans le jeu (le plugin se charge et se relie au
   compagnon) : si quelque chose cloche, désactivez-le.
   1. Dans Azahar : menu « File > Open Azahar Folder > SDMC Folder ». Un dossier s'ouvre.
   2. Copiez-y le dossier « luma » qui se trouve dans « fichiers/plugin-optionnel » (dans le kit).
      S'il existe déjà un dossier « luma », acceptez de fusionner.
   3. Réglages d'Azahar (comme en b), onglet « System », cadre « 3GX Plugin Loader » :
      cochez « Enable 3GX plugin loader ». OK, puis relancez le jeu.
   Au lancement, une notification « Coop XY charge » s'affiche. La touche Select devrait
   ouvrir le menu du plugin (pas encore vérifié dans le jeu) : masquer la ligne d'état,
   afficher un panneau détaillé en haut de l'écran du bas (replié par défaut pour laisser
   l'écran tactile libre).
   Pour l'enlever : décochez « Enable 3GX plugin loader ».

d) Ne lancez qu'un seul Azahar à la fois sur l'ordinateur.

e) Faites une copie de votre sauvegarde (voir la section 6, c'est rapide).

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
2. Double-cliquez sur coop. Tapez 1 (Héberger) puis Entrée. La première fois seulement,
   glissez votre fichier .3ds dans la fenêtre et Entrée (noms des lieux, voir plus haut).
   Puis votre nom et Entrée.
3. Après 10 à 30 secondes, une ligne apparaît :
       ===> Lien à envoyer à votre ami :  https://quelque-chose.trycloudflare.com
   Copiez ce lien et envoyez-le à votre ami (Discord, SMS…).
   Windows : sélectionnez le lien à la souris puis clic droit (ou Ctrl+C).
   Mac : sélectionnez-le puis Cmd+C.
4. Laissez la fenêtre ouverte pendant toute la partie. La fermer arrête la partie.

Vous devez voir, dans la fenêtre :
       [jeu] jeu 0004000000055D00 trouvé dans Azahar     (55E00 pour Y)
       [jeu] carte chargée : joueur en 0, fantôme = emplacement 5 (modèle 2)
   puis, quand l'ami arrive :  « … a rejoint la partie ».

Le lien change à chaque lancement : renvoyez le nouveau lien à chaque partie.


5. JOUER : L'INVITÉ (CELUI QUI REÇOIT LE LIEN)
----------------------------------------------

1. Lancez Azahar et votre jeu, comme l'hôte.
2. Double-cliquez sur coop. Tapez 2 (Rejoindre), collez le lien reçu, Entrée, puis votre
   nom et Entrée.
   Windows : clic droit dans la fenêtre pour coller. Mac : Cmd+V.
3. Vous devez voir « connecté (1 joueur(s) déjà là) » et « [jeu] jeu … trouvé dans Azahar ».


6. VOTRE SAUVEGARDE : RISQUES ET COPIE
--------------------------------------

Ce que fait le mod :
- Il ne touche jamais au fichier de sauvegarde, ni à vos états de sauvegarde (« Save
  State ») d'Azahar. Il ne modifie aucun fichier du jeu sur le disque.
- Pendant la partie, il lit votre position dans la mémoire du jeu.
- Pour afficher l'ami (mode normal, choix 1 et 2 du menu), il ajoute en mémoire un petit
  « crochet » d'une trentaine d'instructions dans le code du jeu, qui permet de demander au jeu de
  créer un personnage et de l'animer. Il vérifie d'abord que c'est bien X ou Y 1.0, sinon
  il passe tout seul à l'ancien mode. Ce crochet n'existe qu'en mémoire : il disparaît
  dès que vous fermez le jeu.
- Il déplace ensuite ce personnage, qui n'a pas de case réelle sur la carte : il ne bloque
  pas le passage et on ne peut pas lui parler. Rien d'autre n'est modifié : pas votre
  équipe, pas vos objets, pas votre argent.
- Le compagnon garde ses propres fichiers à part (nom, journal de la partie), dans
  %APPDATA%\pokemon-xy-coop sous Windows et ~/Library/Application Support/pokemon-xy-coop
  sur Mac. Rien ne se mélange avec la sauvegarde du jeu.

Les risques connus :
- Si vous sauvegardez dans le jeu pendant que l'ami est affiché, le jeu peut enregistrer
  aussi le personnage de l'ami. C'est vérifié avec l'ancien mode (un passant emprunté reste
  là où l'ami l'avait laissé). Avec le héros créé, c'est vu sur le Mac de l'organisateur : il peut
  revenir au rechargement de la partie. Coop le reprend alors en main (correctif de la 0.5).
  Sans coop, il resterait sans doute planté là, immobile (pas vérifié). Ne sauvegardez pas
  pendant le test.
- Si le jeu se fige ou plante, fermez Azahar et relancez : votre dernière sauvegarde est
  intacte, puisque le mod n'y touche pas. Puis essayez l'ancien mode (choix 4 ou 5).
- Pendant qu'une fenêtre du plugin est à l'écran (message, panneau de lieu, invite A devant
  l'ami), le jeu tourne à 20 images par seconde au lieu de 30, puis revient seul à 30. C'est
  une limite d'Azahar : ces fenêtres ne restent donc que quelques secondes (l'invite A 4 s ;
  A ouvre le menu de l'ami même après sa disparition).
- Pas de conflit entre vous deux : chacun joue avec sa propre sauvegarde, sur son
  ordinateur. Rien n'est envoyé ni copié chez l'autre, à part la position.
Conseil : ne sauvegardez pas pendant le test, et gardez une copie.

Faire une copie de la sauvegarde (avant le test) :
1. Fermez le jeu dans Azahar (« Emulation > Stop »).
2. Dans la liste des jeux, clic droit sur Pokémon X (ou Y) > « Open » > « Save Data
   Location ». Un dossier s'ouvre (il s'appelle « data »).
3. Revenez d'un niveau (dossier parent, nommé 00055d00 pour X ou 00055e00 pour Y), copiez
   le dossier « data » et collez-le ailleurs, par exemple sur le Bureau sous le nom
   « sauvegarde X avant coop ».
Pour revenir en arrière : jeu fermé, remplacez le dossier « data » par votre copie.

7. CE QUI SE PASSE EN JEU, ET LES LIMITES CONNUES
-------------------------------------------------

- Allez tous les deux sur la même carte (par exemple Bourg Croquis, la ville de départ,
  ou la même route). Le héros de votre ami apparaît alors et reproduit ses déplacements, avec un
  léger retard (environ 0,2 s plus le réseau). Il marche, court et s'arrête comme lui.
- L'ami apparaît avec son vrai personnage (tenue, coiffure), y compris garçon et fille
  (nouveau en 0.9.7 : vérifié dans X et Y, avec une sauvegarde faite pendant que l'ami est
  là et un changement de carte). Limites : la tenue de l'ami ne change pas s'il en change
  sur la même carte (elle se met à jour à la carte suivante) ; pas encore essayé sur une très
  grande ville (Illumis) ni entre deux vrais joueurs de sexes différents. En cas de souci,
  relancez coop avec la variable COOP_AUTRE_SEXE=0 : l'ami reprend l'apparence de votre héros.
- Héroïne : essayé sur le Mac avec une partie fille face à un garçon, sans blocage. Si le
  jeu se fige quand l'ami arrive, fermez Azahar, relancez coop avec le choix 4 ou 5 (ancien
  mode, voir plus bas) et prévenez l'organisateur.
- Il traverse les murs et les personnages. C'est voulu.
- Menu de l'ami (plugin seulement) : arrêtez-vous sur la case juste à côté de lui, tournez-
  vous vers lui ; « A : <nom> » apparaît en bas à droite de l'écran du haut. Appuyez sur A :
  le jeu se met en pause et le menu s'ouvre (voir son équipe, messages, emotes, Soul Link). Le même
  menu est aussi dans le menu Select, dossier « Ami ». Limite connue : « A : <nom> » peut
  s'afficher pendant un dialogue du jeu ; finissez le dialogue avant d'appuyer sur A.
- Ancien mode, si le nouveau pose problème (jeu figé, personnage absent) : relancez coop
  et choisissez 4 (héberger) ou 5 (rejoindre) au lieu de 1 ou 2. Un personnage de la
  carte est alors emprunté pour jouer l'ami : il glisse sans animation, et sur une carte
  sans personnage l'ami n'apparaît pas (« aucun personnage à emprunter ici »). Chacun peut
  choisir son mode, l'autre n'a rien à changer.
- Si vous n'êtes pas sur la même carte, rien ne s'affiche. C'est voulu.
- Pas encore de repère sur la carte : il viendra avec le plugin. Avec le plugin (étape 2c),
  une ligne en haut à droite dit si l'ami est sur la même carte, ou sur laquelle.
- Équipe de l'ami (plugin seulement) : ouvrez le menu du plugin (touche Select), cochez
  « Panneau du bas detaille ». Le haut de l'écran du bas montre alors son équipe. Décochez
  pour libérer l'écran tactile.
- Si vous relancez le jeu, inutile de relancer coop : il retrouve le jeu tout seul.
- Discussion : tapez un message dans la fenêtre coop puis Entrée, il s'affiche chez l'ami
  (notification en jeu, et page « Messages » du menu). Emotes : /salut, /bravo, /merci, /oui,
  /non, /attends, /suis, /rire, /gg, /aide (liste : /aide). /equipe montre l'équipe de l'ami
  dans la fenêtre coop.
- Soul Link (0.7, à essayer). Les deux joueurs connectés, l'un tape /soullink nouveau dans
  la fenêtre coop. Ensuite :
    - chaque Pokémon qui arrive dans votre équipe est noté avec son lieu de rencontre (le
      starter compte aussi, à son lieu de rencontre). Seule la première rencontre de chaque lieu compte ;
      les œufs et les Pokémon échangés ne comptent pas. Vos deux Pokémon du même lieu sont liés ;
    - si l'un des deux tombe K.O., le lien casse : une notification arrive chez vous deux,
      par exemple « lien rompu a Route 2 (K.O. de Passerouge), mets Chenipan au PC » ;
    - rencontre ratée (Pokémon mis K.O. ou en fuite avant la capture) : menu de l'ami >
      Soul Link > « Rencontre ratee ici », ou /soullink rate dans la fenêtre coop. Le lien
      de ce lieu casse aussi ;
    - la page Soul Link liste d'abord les Pokémon à mettre au PC, puis chaque lieu ;
      /soullink donne le même état dans la fenêtre coop.
    - 0.9.10 : la rencontre ratée est notée toute seule (fuite ou sauvage K.O.) ; les combats de
      dresseur ne comptent pas comme rencontre (si le mod hésite, il vous demande d'utiliser
      « Rencontre ratee ici ») ;
    - règles par défaut : clause doublons (une espèce déjà capturée ne compte pas, la rencontre
      suivante compte), Pokémon reçus sans combat (starter, fossile, œuf, don) dans un lien « Don »
      du lieu, à part de la rencontre sauvage ; chromatique toujours gardé, hors lien. Pour les retirer :
      /soullink nouveau sans-doublons dons-au-lieu ;
    - équipe entière K.O. : fin du run annoncée aux deux ; /soullink continuer pour poursuivre.
  Limites : par défaut le jeu n'est pas modifié (rangez vous-même le Pokémon au PC).
  Blocage (actif par défaut depuis la 0.9.18 ; COOP_SOULLINK_BLOQUER=0 ou « -soullink-bloquer=false »
  pour l'arrêter) : met à 0 PV les Pokémon d'un lien rompu, seulement
  quand vous marchez (jamais en combat), et jamais votre dernier Pokémon valide. Vu dans le
  vrai jeu : 0 PV tenu après une sauvegarde et un rechargement. Pas encore essayé : après un
  soin au Centre Pokémon. Faites une copie de la sauvegarde avant. Depuis la 0.9.11, une capture envoyée directement au PC (équipe pleine)
  est notée aussi, si coop tournait à ce moment-là. Un K.O. soigné en moins de 3 secondes
  pourrait passer inaperçu.
- Combats (vérifiés dans le vrai jeu, deux jeux sur un même Mac) et échanges (pas encore
  essayés) :
    1. L'hôte, dans Azahar : « Multiplayer > Create Room » (ou « Host Room »). Nom du salon
       au choix, port 24872, et surtout type de salon « Unlisted » : avec « Public » (le
       choix par défaut), Azahar répond « Failed to announce the room to the public lobby.
       Credentials needed ». Puis « Host Room ».
    2. L'ami, dans Azahar : « Multiplayer > Direct Connect to Room », adresse 127.0.0.1,
       port 24872, puis « Connect ».
    3. Chacun choisit un pseudo de 4 à 20 caractères, différent de l'autre.
    4. Dans le jeu, écran du bas, « Passants » : votre ami y apparaît en une vingtaine de
       secondes. Touchez-le, puis Combat (ou Échange). Le jeu demande de sauvegarder avant.
  Le combat complet est vérifié : défi, règles, aperçu des équipes, tours, fin du combat et
  retour sur la carte des deux côtés. L'échange n'a pas pu être essayé : le jeu grise le
  bouton « Échange » tant qu'on n'a qu'un seul Pokémon. Pas encore essayé non plus : entre
  deux ordinateurs éloignés. Faites une copie de la sauvegarde avant (section 6).
  Depuis la 0.7, une coupure d'internet de quelques secondes ne vous sort plus du salon.
- Sauvegarde : voir la section 6.
- Vélo et rollers : pas testés.


8. SI ÇA NE MARCHE PAS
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
    ou demandez à l'organisateur.
La fenêtre se ferme aussitôt
    Lancez-la depuis un terminal pour lire le message : Windows, tapez cmd dans le menu
    Démarrer, glissez coop.exe dans la fenêtre, Entrée. Mac : glissez coop dans le Terminal.

Pour signaler un problème : envoyez à l'organisateur une capture de la fenêtre coop.


9. CE QUI A ÉTÉ VÉRIFIÉ OU NON (30/11/2026)
-------------------------------------------

Vérifié dans le vrai jeu le 30/11 (deux jeux sur le Mac de l'organisateur, par le salon relayé
de coop) : un combat complet entre X et Y. Pas encore : un échange, deux ordinateurs éloignés.

Soul Link vérifié dans le vrai jeu le 30/11 (deux jeux, X en français et Y en anglais) :
starters notés à leur lieu de rencontre chez les deux, rencontre ratée notée au bon lieu (le
lieu de la carte correspond bien au lieu de rencontre des Pokémon), lien rompu annoncé chez
l'ami. Blocage expérimental : Pokémon mis à 0 PV après quelques pas, toujours à 0 après une
sauvegarde, un redémarrage et « Continuer ». Pas encore vu : la page Soul Link à l'écran, un
soin au Centre Pokémon avec le blocage.

Nouveautés de la 0.8, vérifiées seulement par les tests automatiques (jamais vues dans le
vrai jeu) : l'écran d'équipe de l'ami compile, la place des cartes et le déplacement du curseur
sont testés sur l'ordinateur, ainsi que la lecture des lignes de détail envoyées par coop. Les
numéros des fichiers de noms (attaques, talents, objets, espèces, natures) ont été contrôlés
dans X et Y le 30/11 ; leur affichage dans l'écran reste à voir.

Nouveautés de la 0.7, vérifiées par les tests automatiques :
- Soul Link de bout en bout entre deux compagnons, avec des équipes simulées : captures
  notées, œuf et Pokémon échangé ignorés, seconde capture d'un lieu signalée, K.O. annoncé
  chez l'autre avec le Pokémon à mettre au PC, rencontre ratée depuis le menu du plugin.
- Salon d'échange : vrai serveur de salon d'Azahar et deux vrais membres, coupure de 3 s au
  milieu de 2000 paquets dans chaque sens : personne n'est sorti du salon, rien de perdu.
- La page Soul Link du plugin compile, et le traitement de ses lignes est testé sur
  l'ordinateur ; elle n'a jamais été affichée dans le vrai jeu.

Vérifié :
- Le transport : le lien Cloudflare entre Windows et macOS, 30 minutes sans perte ni
  coupure, 56 à 60 ms d'aller-retour.
- Toute la chaîne avec un jeu simulé (même mémoire que X/Y 1.0, sans le vrai jeu), à
  travers le vrai tunnel entre Windows et macOS : le fantôme suit l'ami, dans les deux
  modes.
- Dans le vrai jeu, sur le Mac de l'organisateur : lecture de la position, et personnage créé et
  animé qui suit des positions reçues par le réseau local (un seul jeu, ami simulé).
- Deux vrais jeux en même temps sur le Mac de l'organisateur (deux Azahar, deux coop reliés) :
  30 minutes sans blocage, chaque héros suit l'autre, équipe de l'ami lue et affichée.

Pas encore vérifié :
- Deux vrais jeux sur deux ordinateurs différents, à travers internet : c'est ce test.
- Le menu de l'ami est vérifié dans le vrai jeu sur le Mac (A devant l'ami, page équipe,
  emotes) ; pas encore essayés en vrai : la page Messages, la réception d'une emote chez
  l'ami, une vraie coupure d'internet (vérifiée seulement par les tests automatiques).
- Le panneau d'équipe sur plusieurs lignes dans le vrai jeu (vérifié seulement sur le
  découpage du texte).
- Azahar sous Windows avec le vrai jeu. Sans le jeu, c'est vérifié : sous Windows, le vrai
  Azahar 2127.0.1 charge le plugin, qui se relie au compagnon, et son serveur RPC répond.
- Ce que devient le héros de l'ami dans une sauvegarde rechargée sans coop.
- Une partie où l'on joue l'héroïne (fille).
- Les versions du jeu d'autres régions que l'Europe (probablement identiques, non vérifié).
