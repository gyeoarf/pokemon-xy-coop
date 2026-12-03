# Protocoles du mod coop (version 1)

Deux liens distincts :

1. **Lien local** plugin ⇄ compagnon, sur la même machine.
2. **Lien réseau** compagnon ⇄ compagnon, à travers le tunnel (ou en direct).

## 1. Lien local (plugin ⇄ compagnon)

- TCP, le compagnon écoute sur `127.0.0.1:47810`, le plugin se connecte (et se reconnecte
  toutes les 2 s). Sous Azahar, le service réseau émulé `soc:U` utilise directement les
  sockets de l'ordinateur : `127.0.0.1` vu du jeu est la boucle locale de l'ordinateur.
- Port réglable côté plugin : un nombre écrit dans `sdmc:/luma/plugins/coop-port.txt` remplace 47810
  (deux jeux sur un même ordinateur : chaque Azahar a sa carte SD, chaque compagnon son `-plugin-addr`).
- Texte UTF-8, une commande par ligne, champs séparés par des espaces, 200 caractères max.
- Commande inconnue : ignorée (compatibilité).
- Plusieurs clients locaux peuvent être reliés en même temps (jusqu'à 4) : le plugin 3GX, qui dessine,
  et le pilote RPC, qui lit la position et anime le fantôme. Le compagnon envoie chaque ligne à tous ;
  chacun ignore ce qui ne le concerne pas (`GHOST` pour le plugin, `TOP`/`BOT`/`MARK`/`NOTIFY` pour le pilote).
- Ligne `TOP` : « <ami> : sur la meme carte » ou « <ami> : <nom de zone> » quand les joueurs ne sont pas
  sur la même carte (table `companion/internal/zones`, « zone N » si le nom n'est pas encore saisi).

Plugin → compagnon

| Ligne | Sens |
|---|---|
| `HELLO <version> <titleid hex 16> <version du jeu>` | à la connexion (X = `0004000000055D00`, Y = `0004000000055E00`) |
| `PING <n>` | chaque seconde, mesure l'aller-retour local |
| `TOUCH <x> <y>` / `TOUCHUP` | stylet sur l'écran du bas (démo du spike 1) |
| `POS <zone> <x> <y> <z> <dir> <anim>` | position du joueur, 20 fois par seconde. `x y z` en unités du jeu (une case = 18), `dir` = lacet en radians (0 bas, π/2 droite, π haut), `anim` : 2 arrêt, 4 marche, 5 course. Envoyé aujourd'hui par `rpcpilot` (RPC d'Azahar), plus tard par le plugin |
| `TEAM <n> <espèce>,<niveau>,<pv>,<pvmax>,<statut>,<objet>,<nom> ...` | équipe du joueur (étape 2), relue toutes les 3 s, envoyée si elle change et au moins toutes les 15 s. `nom` = surnom, espaces remplacés par `_` ; par défaut c'est le nom de l'espèce dans la langue du joueur |
| `NEAR 1` / `NEAR 0` | le joueur est à l'arrêt sur la case voisine de l'ami et tourné vers lui (ou ne l'est plus). Le compagnon renvoie la ligne telle quelle à tous les clients locaux : le plugin peut s'en servir pour ouvrir son menu quand on appuie sur A. Limite connue : ne dit pas si un dialogue du jeu est ouvert |
| `LOOK <modèle> [sexe] [tenue hex] [fin de tenue hex]` | apparence du héros (pilote, à chaque changement et toutes les 5 s). `-` = inconnu. Modèle 1 fille, 2 garçon ; tenue détaillée plus bas |
| `TEAMJ <json>` | équipe complète (remplace `TEAM`), même forme que `state.team` : `sp lv hp hpmax st item name ec moves ability nature gender form shiny ball met egg ht` (`ht` = Pokémon échangé, PK6 +0x93 non nul ; 0.7) |
| `SLAPPLIED <ec hex>` | pilote : Pokémon de la liste `SLBLOCK` mis à 0 PV (expérimental). Le compagnon note `sl_applied` une fois |
| `SLLAST <ec hex>` | pilote : Pokémon de `SLBLOCK` laissé tel quel, c'est le dernier Pokémon valide de l'équipe |
| `SLMISS` | menu Soul Link du plugin : première rencontre de la carte courante ratée (0.7). Le compagnon répond par `NOTIFY` |
| `BATTLE <zone> <genre> <sp>:<niv>... mode:<hex>` | pilote, 0.9.10 : début de combat. `genre` : `sauvage`, `horde` (sauvage à 5) ou `dresseur` d'après le mot à 0x08D03400 (0x100 sauvage, 0x102 dresseur ; candidat relevé le 30/11 sur X avec un seul dresseur, valeur donnée dans `mode:`) ; autre valeur : `horde` (5), `dresseur` (2 à 4), `?` (un seul). Lu dans le processus de combat (0x08C6701C, relevés du 30/11) |
| `BOXNEW <json>` | pilote, 0.9.11 : Pokémon nouveaux dans le PC (capture avec l'équipe pleine), même forme que `TEAMJ` sans niveau ni PV. Boîtes lues à 0x08C861B8 + 232 × case (31 × 30 cases, PK6 chiffré ; relevé du 30/11 sur X), 1, 4 et 10 s après une capture et toutes les 60 s ; la première lecture sert de référence |
| `BFAINT <ec hex>` | pilote : un Pokémon du joueur tombe à 0 PV pendant le combat (noté `sl_faint` tout de suite) |
| `BATTLEEND <issue> <sp> <niv>` | pilote : fin du combat ; `capture`, `ko` (adversaires K.O.), `perdu` (toute l'équipe K.O.), `fuite` |
| `EMOTE <id>` | emote choisie dans le menu du plugin (`salut bravo merci oui non attends suis rire gg aide`) |
| `PCALLED <n°> <0 fait\|4 refusé\|9 rejeté> <résultat hex> <raison>` | réponse à `PCALL` (raison du refus : 1 processus, 2 main retirée, 3 moins de 2 s ; du rejet : 5 trop tard, 6 ligne invalide, 7 porte pas prête, 8 appel déjà en attente) |
| `LOOPPROBE <état> <tours> <tours occupés> <code> <code> [<porte> <chargements> <tours depuis> <appels> <refus>]` | toutes les 5 s, une fois `LOOPPROBE` ou `PORTE` reçu : crochet de boucle du plugin (état 1 posé, -1 refusé, -2 code inattendu) ; avec `PORTE`, détour du chargement de carte (même codes), chargements vus, tours de boucle depuis le dernier, appels exécutés et refusés par la porte du plugin |

Compagnon → plugin

| Ligne | Sens |
|---|---|
| `PONG <n>` | réponse au ping |
| `LOOPPROBE` | essai (COOP_CROCHET_ESSAI=1) : poser le crochet de boucle, qui compte les tours |
| `PCALL <n°> <1\|3> <fonction> <r0> <r1> <r2> <r3> <données hex\|-> <décalages\|->` | par défaut depuis 0.9.36 (COOP_CREATION_PLUGIN=0 pour couper), avec `PORTE` : appel fait par le plugin dans le fil du jeu, données recopiées dans sa mémoire juste avant ; les arguments et les mots des données (aux décalages donnés, en octets) compris entre 0xB0F00000 et 0xB0F00100 désignent ces données. Drapeau 3 : refusé si le jeu n'est pas libre (même règle que la porte). Pas pris en 1,5 s : abandonné, jamais fait en retard |
| `PORTE` | par défaut depuis 0.9.36 (COOP_PORTE_PLUGIN=0 pour couper) : le plugin tient la porte d'appel (voir `docs/porte-appel.s`) : crochet de boucle, détour du chargement de carte (0x3B880C), appels de la boîte exécutés quand la porte du compagnon n'est pas posée, refus d'une création pendant les 120 tours (2 s de jeu) qui suivent un chargement, place de création prêtée par le plugin |
| `TOP <texte>` | ligne d'état de l'écran du haut |
| `BOT <texte>` | ligne d'état de l'écran du bas |
| `MARK <x> <y> <nom>` / `MARK -` | repère de l'ami sur l'écran du bas / le masquer |
| `NOTIFY <texte>` | notification en jeu (5 s) |
| `GHOSTLOOK <modèle> [tenue hex] [fin de tenue hex]` | apparence de l'ami (pour le pilote), voir « Apparence réelle de l'ami » |
| `GHOSTEMOTE <id>` | l'ami a fait une emote (pour une future animation du fantôme) |
| `NEAR 1 <ami>` / `NEAR 0` | le joueur est devant l'ami (calculé par le pilote) : le plugin ouvre son menu sur A |
| `FTEAM <n>` puis `FMON <i> <texte>` | équipe de l'ami, une ligne lisible par Pokémon (page texte, plugins 0.6/0.7) |
| `FMOND <i> <espèce> <niveau> <pv> <pvmax> <sexe> <statut> <chroma> <œuf> <nom>` | 0.8 : champs d'une carte de l'écran d'équipe (sexe 0 mâle, 1 femelle, 2 asexué ; statut `-`, `KO`, `PAR`, `SOM`, `PSN`, `TOX`, `BRU`, `GEL`) |
| `FMONX <i> <détail>` | 0.8 : détail du Pokémon (écran du haut), morceaux séparés par ` \| ` : nom (espèce), niveau et PV, nature, talent, objet, attaques |
| `IMG <clé> <l> <h>` | 0.9 : début d'une image RGBA8 (l x h, lignes de haut en bas) lue dans le jeu du joueur ; clés `icon:<espèce>`, `icon:egg` |
| `IMGD <clé> <base64>` | 0.9 : morceau de pixels (600 caractères au plus par ligne, envoyé sans repli d'accents ni coupure à 200) |
| `IMGE <clé>` | 0.9 : fin de l'image, visible si complète ; renvoyées à chaque reconnexion du plugin ; budget plugin 2 Mo |
| `IMGX` | 0.9 : oublier toutes les images |
| `FMONT <i> <champ> <clé>` | 0.9.2 : texte de la carte rendu avec la police du jeu du joueur (image `txt:…` blanche ; nom teint en noir, sexe en bleu/rose ; niveau et PV cernés de noir) ; champs `nom`, `sexe`, `n`, `niv`, `pv`, `slash`, `pvmax` ; seulement si coop a trouvé la police |
| `UITXT <id> <clé>` | 0.9.8 : libellé du menu A ou de l'invite rendu avec la police du jeu ; id `titre`, `equipe`, `messages`, `emotes`, `echange`, `soullink`, `ami` (nom de l'ami), `touche` (lettre A) |
| `TOPI <clé 1> [<clé 2>]` | 0.9.8 : panneau de lieu du jeu (écran du haut) : ligne 1 nom de l'ami (19 px), ligne 2 son lieu ou l'état (15 px) ; le panneau redescend seulement quand le texte change |
| `NOTE <clé> [<clé 2>]` | 0.9.8 (deux lignes en 0.9.9) : image du texte (police du jeu) de la ligne `NOTIFY` qui suit ; le plugin l'affiche dans une fenêtre du jeu (menu_win_lu) 5 s, sinon notification simple |
| `GHOSTSPEED <v>` | 0.9.9, au pilote : vitesse du jeu de l'ami (1 = 100 %) ; le pilote règle l'animation du fantôme (acteur + 0x1E0) sur vitesse de l'ami / vitesse locale |
| `FMONI <i> <clé>` | 0.9 : icône (clé d'image `icon:<n>`, n = entrée de a/0/9/3) de l'emplacement i, envoyée après FMOND |
| (images `ui:<nom>`) | 0.9 : images de l'écran d'équipe du jeu, envoyées à chaque connexion du plugin : pokelist_0, pokelist_select, pokelist_base, pokelist_base_top, pokelist_bg, hp_bar, hp_bar_filler, sick_icon_*, dead_icon, item_hold_icon, rare_icon |
| `SLBLOCK [ec hex ...]` | pour le pilote, seulement avec `-soullink-bloquer` : liste complète des Pokémon à garder à 0 PV (vide = aucun) |
| `SL <n>` puis `SLL <i> <texte>` | page Soul Link toute prête (24 lignes au plus) : état du run, Pokémon à mettre au PC, un lieu par ligne (0.7) |
| `CHAT <texte>` | message ou emote, ajouté à l'historique du plugin (6 derniers). Tout l'historique est rejoué quand le plugin se reconnecte |
| `GHOST <zone> <x> <y> <z> <dir> <anim>` / `GHOST -` | position de l'ami (mêmes champs que `POS`) / l'ami est parti. Le destinataire n'affiche le personnage que si `zone` est la carte courante |

Pourquoi du texte : facile à déboguer (`nc 127.0.0.1 47810` simule le compagnon côté plugin,
un script Python simule le plugin côté compagnon), et le débit est minuscule.

Du pilote au compagnon, 0.9.9 : `SPEED <v>`, vitesse du jeu local lue par la requête RPC GetPerfStats
d'Azahar (type 7, emulation_speed, 9e double de la réponse) ; le compagnon la met dans l'état `speed`.

## 2. Lien réseau (compagnon ⇄ compagnon)

- WebSocket (`/ws`), une trame texte = un message JSON. L'hôte expose aussi `/healthz`.
- Topologie en étoile : le compagnon de l'hôte embarque le serveur (« hub ») ; l'hôte s'y
  connecte lui-même en local comme un joueur ordinaire ; l'invité s'y connecte par le tunnel.
- Enveloppe : `{"v":1,"type":"...","from":"<peer_id>","ts":<ms unix>,"body":{...}}`.

| type | sens | fiabilité | contenu |
|---|---|---|---|
| `hello` | joueur → hôte | — | `proto`, `app`, `peer_id` (stable, sur disque), `name`, `game` (X/Y), `game_ver`, `known` |
| `welcome` | hôte → joueur | — | `peers`, `host`, `known` (vecteur de l'hôte) |
| `reject` | hôte → joueur | — | `code` (`version`, `full`), `message` lisible |
| `peer_join` / `peer_leave` | hôte → tous | — | `peer_id`, `name`, `game` |
| `state` | joueur → autres (relayé) | **non fiable**, dernière valeur | `seq`, `zone`, `pos`, `dir`, `anim`, `touch`… (champs optionnels) |
| `state.look` | champ optionnel de `state` | dernière valeur | `{model, gender?, outfit?}` : apparence choisie |
| `state.team` | champ optionnel de `state` | dernière valeur | liste `{sp, lv, hp, hpmax, st, item, name}` plus, depuis 0.6, `ec, moves, ability, nature, gender, form, shiny, ball, met, egg` ; affichée chez l'ami sur la ligne `BOT` : « Lea : Grenousse N5 19/19 » (« KO » si 0 PV) |
| `event` | joueur → autres (relayé) | **fiable**, journalisé | `origin`, `n`, `kind`, `at`, `data` |
| `sync_req` | joueur → hôte | — | `known` : demande ce qui manque |
| `ping` / `pong` | joueur ⇄ hôte | — | `t0` (ns, horloge de l'émetteur) |

Règles de version : `v` = version majeure. Différente → `reject` avec un message clair.
Types et champs inconnus : ignorés.

États « dernière valeur » (`look`, `team`) : renvoyés à la connexion, à l'arrivée d'un joueur et
toutes les 10 s, pour qu'un nouveau venu ou un joueur reconnecté les ait vite. Pendant une coupure,
le fantôme est masqué (`GHOST -`) et réapparaît avec les premières positions reçues.

Événements de l'étape 2 : `chat` `{text}` et `emote` `{id}`. Rattrapés après une coupure comme les
autres ; un message de plus de 10 minutes rejoint l'historique sans notification en jeu. On ajoute donc sans casser ; on n'incrémente `v` que
pour un changement incompatible.

### Événements et registre partagé (préparation du Soul Link)

Il n'y a pas de serveur central : **chaque joueur garde une copie du journal**
(`journal.jsonl` dans le dossier de configuration du compagnon ; l'hôte garde en plus
`hub-journal.jsonl`).

- Identifiant unique d'un événement : `(origin, n)`, `n` croissant sans trou par joueur.
- Un événement est écrit sur disque (`fsync`) **avant** d'être envoyé : un crash ne le perd pas.
- À chaque connexion, `hello.known` et `welcome.known` donnent, par joueur, le plus grand `n`
  tel que `1..n` sont présents. Chacun renvoie à l'autre ce qui lui manque. Fusion idempotente.
- Conséquence : on peut jouer seul, les événements (captures, K.O.) partent à la reconnexion.
- Test automatique : `companion/internal/peer/peer_test.go` (événements créés hors ligne,
  puis resynchronisés sans doublon).

Registre Soul Link (`companion/internal/soullink`) : recalculé à partir du journal par une fonction
pure, triée par `(at, origin, n)`, donc identique chez les deux joueurs. Événements : `sl_run {run, name,
players, dupes, gifts}`, `sl_catch {run, loc, ec, sp, name, shiny, gift}` (première rencontre du lieu), `sl_miss {run, loc}`,
`sl_faint {run, ec}`, `sl_applied {run, ec}`, `sl_wipe {run}`, `sl_continue {run}`. Un K.O. ou une rencontre ratée rompt le lien du lieu.
Commandes de la fenêtre coop : `/soullink` (état), `/soullink nouveau`, `/soullink rate`.

Relié à l'équipe lue (0.7, `soullink.Observe`) : à chaque `TEAMJ`, le compagnon émet `sl_catch` pour un
Pokémon jamais annoncé (ni œuf, ni échangé, `met` non nul ; le starter compte, à son lieu de rencontre) et
`sl_faint` pour un Pokémon du run à 0 PV. La rupture d'un lien est annoncée chez les deux joueurs
(`NOTIFY` + `CHAT`), avec le Pokémon à mettre au PC ; la page `SL/SLL` les liste (`soullink.Warnings`), comme
une seconde capture sur un même lieu (ne compte pas). Une rencontre ratée se note au lieu de la carte où
est le joueur (`zoneplaces.json`). **Le jeu n'est pas modifié** : c'est le joueur qui range le Pokémon au PC
(étape 3 : le rendre inutilisable automatiquement après le combat).

Blocage automatique, EXPÉRIMENTAL (option `-soullink-bloquer` de
`coop host` / `coop join`, désactivée par défaut) : le compagnon envoie au pilote `SLBLOCK` avec les
Pokémon signalés ; le pilote met leurs PV courants à 0 (2 octets chiffrés des statistiques, +0x158+8 ;
rien d'autre n'est écrit) et répond `SLAPPLIED`. Il n'écrit que si le joueur a marché dans le décor
dans les 1,5 s précédentes : jamais en combat (l'équipe y est une copie réécrite à la fin [H]), ni dans
un menu ou pendant une sauvegarde. Un Pokémon soigné au Centre est remis à 0 au pas suivant. Jamais le
dernier Pokémon valide de l'équipe (`SLLAST` à la place). Un Pokémon d'un lien déjà rompu à 0 PV n'est pas
compté comme un nouveau K.O. Vérifié dans le vrai jeu (30/11, Mac) : mis à 0 PV après quelques pas, tenu
après sauvegarde, redémarrage et « Continuer ». Pas encore : soin au Centre, combat sauvage ensuite. Vérifié
avec le jeu simulé (`TestPilotBlocksOnlyWhileWalking`) : aucune écriture pendant un « combat », emplacement
intact (somme de contrôle), l'autre Pokémon inchangé. Pistes plus propres pour plus tard : déplacer le
Pokémon au PC (adresses des boîtes inconnues), ou un drapeau du jeu.

Vérifié dans le vrai jeu (30/11) : l'indice du nom de lieu d'une zone (+0x1C) est bien la numérotation du
« lieu de rencontre » des Pokémon (rencontre ratée sur la carte du starter : « déjà une rencontre à
Quarellis »). Limites connues [H] : depuis 0.9.11 le PC est lu aussi (`BOXNEW`), mais un Pokémon arrivé au PC pendant
que coop ne tournait pas n'est noté qu'en arrivant dans l'équipe ;
un K.O. soigné en moins de 3 s (relecture de l'équipe) passerait inaperçu.

Soul Link automatique (0.9.10, règles choisies par l'organisateur le 30/11) :
- Début d'un combat sauvage sur un lieu où le joueur n'a pas encore sa rencontre : `NOTIFY` « 1re rencontre
  de <lieu>, c'est elle qui compte » (ou « liée au <Pokémon> de <ami> »). Lieu déjà pris : « ne compte pas ».
  Genre `?` (mot du genre inconnu, un seul adversaire) : « (si sauvage) ».
- Fin de cette première rencontre sans capture : `sl_miss` tout seul si elle est sûrement sauvage (horde, ou
  fuite : on ne fuit pas un dresseur) ; sinon le joueur est invité à utiliser « Rencontre ratée ici ».
- Capture d'un seul côté : le lien reste « en attente » et le Pokémon utilisable ; si l'ami rate sa
  rencontre, le lien est rompu. La capture est annoncée (« en attente de l'ami » ou « lié au … de … »).
- Options du run (`sl_run {dupes, gifts}`, `/soullink nouveau [sans-doublons] [dons-au-lieu]`, les deux
  actives par défaut) : clause doublons (une espèce déjà capturée par le joueur dans le run ne compte pas et
  laisse le lieu libre ; même espèce seulement, pas encore la famille d'évolution) ; dons à part (`sl_catch
  {gift}` : Pokémon arrivé sans combat depuis 30 s, œuf reçu (`eggloc`, PK6 +0xD8) ; lien « Don : <lieu> »
  distinct de la rencontre sauvage du lieu).
- Chromatique (`sl_catch {shiny}`) : toujours capturable, hors lien, jamais bloqué.
- Combat `perdu` : `sl_wipe`, fin du run annoncée aux deux ; `/soullink continuer` émet `sl_continue`.
- Randomiseur de coop (0.9.12) : `sl_run {seed, seed_each}` (`/soullink nouveau aleatoire` : même graine
  pour tous, rencontres identiques, même entre X et Y ; `aleatoire-chacun` : graine propre à chaque joueur,
  dérivée de la graine du run et de son identifiant). Chaque compagnon fabrique a/0/1/2 depuis le jeu de
  son joueur (`internal/randomizer` : espèce de chaque case tirée de (graine, zone, case), niveaux
  inchangés, légendaires exclus, une espèce par horde) et l'écrit dans
  `<dossier d'Azahar>/load/mods/<TitleID>/romfs/a/0/1/2` (chargé à la place du fichier du jeu, vérifié le
  30/11 sur Mac), avec `coop-randomiseur.json` à côté. Le jeu doit être relancé. Hors run :
  `coop randomiser <graine> [base|stade] [legendaires] [dresseurs] [starters] [ct] [objets] [apprenants|apprenants-famille]` / `coop randomiser retirer`. Une espèce d'origine
  d'une zone est toujours remplacée par la même espèce (chances d'apparition gardées). Options du run
  (`sl_run {rand}`) : `base` (formes de base seulement), `stade` (même stade d'évolution que l'espèce
  d'origine), `legendaires` ; stades calculés depuis a/2/1/5 (évolutions, vérifié sur X et Y).
- Options du randomiseur ajoutées en 0.9.14 (non activées par défaut, pas encore essayées en jeu) :
  `dresseurs` (a/0/3/8 et a/0/4/0 : espèce de chaque Pokémon de dresseur tirée de (graine, dresseur,
  espèce d'origine), niveaux gardés, attaques imposées retirées pour que le jeu donne celles du niveau,
  forme 0), `starters` ou `dons` (DllField.cro : dons et Pokémon fixes ; DllPoke3Select.cro : les trois
  starters, identiques à l'écran de choix et dans l'équipe, pris parmi les formes de base qui évoluent deux fois ; dons sans doublon ; Xerneas et Yveltal inchangés), `ct`
  (contenu des CT tiré sans doublon par un `exefs/code.ips` sur la table des CT, CS inchangées ;
  compatibilités et textes des objets inchangés). Les fichiers modifiés sont listés dans
  `coop-randomiseur.json` et retirés par `coop randomiser retirer`. Vérifié en jeu le 30/11 (X) : dresseurs
  tirés sans plantage, .cro modifiés acceptés par Azahar, table des CT changée en mémoire.
- Option `objets` (0.9.15, format repris d'UPR ZX, pas encore essayée) : a/0/3/1 (scripts AMX), entrée 17
  à partir de 0xB04 (objets au sol) et entrée 26 à partir de 0xB18 (objets cachés), un u16 objet tous
  les 12 octets des données décompressées. Les objets ordinaires sont mélangés entre eux ; CT, CS, objets
  rares, Master Ball et objets inutilisés restent en place. 30/11 : un mélange entre les deux listes (qui
  changeait la taille des scripts) figeait le jeu à l'entrée de la forêt de Neuvartault ; depuis 0.9.17 le
  mélange se fait dans chaque liste, entre objets de même taille compressée (scripts de taille identique),
  et la recompression doit redonner exactement le script d'origine. `COOP_OBJETS_ESSAI=identite` réécrit
  les scripts sans rien changer (contrôle).
- Reprise (0.9.20, fenêtre seulement) : un run créé avant le lancement de coop est en pause (`pause`,
  `cree` dans `@soullink`) : rien n'est noté ni bloqué (SLBLOCK vide) avant `/soullink reprendre` ;
  `/soullink arreter` émet `sl_stop` (plus de run en cours, pour les deux joueurs).
- Versions (0.9.20) : l'hôte refuse (reject « app ») un hello dont `app` diffère du sien ; la fenêtre
  reçoit `@refus <texte>` (bandeau, partie « refusée »). Plugin connecté avec un jeu autre que la 1.0
  (version de titre ≠ 0) : `@alerte <texte>` et notification en jeu. État Soul Link pour la fenêtre :
  `paires` (lieu, moi, ami, etat ok/attente/perdu), `hors` (Pokémon qui ne combattent plus), `fin`.
- Fenêtre Coop XY (0.9.19) : coop lancé par la fenêtre (`COOP_FENETRE=1`) écrit l'état du run dans son
  journal, en `@soullink {"actif","nom","regles","aleatoire","termine","lignes"}` à chaque changement ;
  la fenêtre l'affiche et crée un run par `/soullink nouveau …` (cases à cocher).
- Pokémon qui suit (0.9.19, pas encore essayé dans le vrai jeu par le compagnon ; prototype vérifié par
  le fil du Mac) : modèles de carte 0x1000 à 0x101A de a/0/2/2 (entrée de 0x18 octets lue dans le jeu du
  joueur), chargés comme le personnage de l'ami (table des modèles de la carte, 32 entrées au plus),
  personnage d'identifiant 0xF2 déguisé pour la sauvegarde, placé une case derrière le joueur sur son
  chemin ; animations 2/4/5. Seulement pour une quinzaine d'espèces (table dans internal/pilot/follow.go).
  `COOP_SUIVEUR=0` le coupe.
- Notifications en jeu : `NOTE <clé 1> [<clé 2> [<clé 3>]]` (jusqu'à trois lignes de 320 px, coupées
  au pixel près avec la police du jeu) ; plus long : notification simple du plugin.
- 30/11 : le gel venait en fait du fichier des rencontres a/0/1/2, recompressé jusqu'en 0.9.17 en LZ11
  « littéral seul » (forêt de Neuvartault : 8 087 octets dans le jeu, 19 152 dans le fichier, plus que ses
  17 020 octets décompressés). Depuis 0.9.18 : vraie compression LZ11 (découpage optimal).
- Options `apprenants` et `apprenants-famille` (0.9.16, format repris d'UPR ZX, pas encore essayées) :
  a/2/1/8, une entrée de 0x40 octets par espèce puis par forme, plus une dernière entrée qui recopie
  toutes les autres (réécrite aussi) ; bits des CT à 0x28 (CT01 = bit 0, CS01 à CS05 = bits 100 à 104).
  Chaque Pokémon garde son nombre de CT apprenables, tirées au hasard ; CS inchangées. Avec `-famille`,
  une évolution (ou une forme) peut apprendre toutes les CT de la forme précédente.

Conflit entre deux captures « premières » sur un même lieu : tranché par l'ordre `(at, origin, n)`,
identique chez les deux joueurs.

## Noms des lieux (aucun fichier du jeu distribué)

`zonenames [-langue fr] <dump du joueur.3ds>` lit le jeu du joueur sur sa machine et écrit, dans le dossier
de données du compagnon : `zones.json` (numéro de zone → nom du lieu, 360 zones) et `places.json` (indice de
lieu → nom ; c'est l'indice « lieu de rencontre » enregistré dans chaque Pokémon) et, depuis la 0.7,
`zoneplaces.json` (zone → indice de lieu, pour le Soul Link). Le compagnon charge ces fichiers au démarrage ; sans lui, la ligne `TOP` affiche « zone N ».
Sources dans le jeu : en-têtes de zone = dernier fichier de `a/0/1/2` (0x38 octets par zone, indice du nom
en +0x1C sur 10 bits) ; noms = fichier de texte 72 de `a/0/7/<langue>` (2 ja, 4 en, 5 fr, 6 it, 7 de, 8 es, 9 ko).

## Noms des attaques, talents, objets (écran d'équipe, 0.8)

`coop lieux` écrit aussi `names.json` (listes `attaques`, `talents`, `objets`, `especes`, `natures`) lus dans les
textes du jeu du joueur (`a/0/7/<langue>`), fichiers vérifiés sur X (fr) et Y (en) 1.0 le 30/11 [V] :
13 attaques (618 entrées), 34 talents (189), 96 objets (718 ; le 98 est une seconde liste d'objets),
80 espèces (800, 0 = Œuf), 47 natures (26, la dernière est un gabarit retiré ; le 51 = rubans) ; 72 = lieux.
La clé `_version` (2 depuis la 0.8.1) fait relire le fichier quand les numéros changent. Un fichier dont le
nombre d'entrées ne colle pas est ignoré : le détail affiche alors « attaque 33 ». Le compagnon retient le fichier du jeu (`jeu.json`) et relit
ces tables tout seul quand une version en ajoute une.

## Apparence réelle de l'ami (tenue, coiffure, garçon ou fille)

- `LOOK <modèle> - <hex> [<fin hex>]` (pilote → compagnon) : l'apparence lue dans le jeu du joueur, soit 8 octets
  d'en-tête (emplacement du joueur +0x998) puis la liste des pièces (u16, +0x9A4 à +0x9E4, 0x40 octets).
  `<hex>` = les 56 premiers octets (en-tête + 0x30 octets de pièces, ce qu'envoyaient les kits 0.9.x),
  `<fin hex>` = les 16 derniers octets de la liste (depuis la 0.9.7). Le compagnon les met dans
  `state.look.outfit` et `state.look.outfit_end` ; chez l'ami ils arrivent par `GHOSTLOOK <modèle> <hex> [<fin hex>]`.
- Compatibilité : un pilote ou un compagnon 0.9.x ignore la fin et garde l'apparence de 56 octets ; un pilote 0.9.7
  qui ne reçoit pas la fin crée le personnage exactement comme en 0.9.x (liste de 0x30 octets).
- Le pilote crée alors le personnage avec cette description (4e argument de la fonction de création du jeu).
  Si le modèle (1 héroïne, 2 héros) n'est pas chargé sur la carte, il l'ajoute à la table des modèles et
  demande son chargement. Si le jeu ne construit pas le personnage en 4 s, repli sur l'apparence locale.
- Un fantôme simple déjà présent est remplacé dès que l'apparence de l'ami est connue.
- Ami de l'autre sexe (actif par défaut dans coop depuis 0.9.7, `COOP_AUTRE_SEXE=0` le coupe ; `rpcpilot -autre-sexe`) : il faut
  l'apparence complète. Le pilote charge le modèle de l'ami, demande sa tenue au gestionnaire de ressources
  (0x19A704) avec l'apparence telle que l'ami l'envoie (en-tête inchangé, liste complète de 0x40 octets
  obligatoire), attend qu'elle soit chargée (5 s au plus, 2 s en pratique), puis crée le personnage avec
  exactement la même apparence. Sinon, repli sur le double du joueur local. Une seule tenue d'ami par carte
  (le jeu n'a que 2 emplacements pour les tenues complètes). Vérifié par appels directs dans X et Y ;
  pilote complet vérifié avec un ami simulé : sauvegarde avec l'ami présent (le fantôme est déguisé en double
  du joueur dans la sauvegarde), fantôme ancien revenu d'une sauvegarde remplacé, changement de carte.
  Limites : un seul ami avec vraie apparence, pas de mise à jour si l'ami change de tenue sur la carte,
  non essayé sur une très grande carte (Illumis) ni avec deux vrais joueurs de sexes différents.
- Vérifié à deux jeux avec deux héros garçons.
- Garçon et fille ensemble (essayé avec une vraie partie fille) : le jeu ne construit PAS le personnage de
  l'autre sexe, ses pièces n'étant pas chargées. Le pilote le refuse donc d'emblée et garde l'apparence
  locale. Raison de sécurité : un emplacement portant un modèle absent de la carte fige le jeu au
  rechargement d'une sauvegarde ; `DropForeignGhostSlots` libère tout emplacement de ce genre.
- Pas encore vérifié : une tenue modifiée en boutique, deux héroïnes.

## Échanges et combats natifs : salon Azahar relayé (`/room`)

Le sans-fil local de X/Y passe, sous Azahar, par un salon (`Multiplayer`, protocole ENet sur UDP,
port 24872). Le tunnel ne transporte que du WebSocket : le compagnon emballe donc chaque datagramme
UDP dans un message WebSocket binaire (`internal/roomrelay`).

- Hôte : son Azahar ouvre le salon (`Multiplayer > Create Room`, port 24872, type « Unlisted » : « Public »
  exige un compte et échoue avec « Credentials needed »). `coop host` sert `/room`
  sur le même serveur que `/ws` : chaque connexion reçoit sa socket UDP vers `127.0.0.1:24872`.
- Invité : `coop join` écoute en UDP sur `127.0.0.1:24872` et relie chaque source à `/room` de l'hôte.
  Son Azahar rejoint par `Multiplayer > Direct Connect to Room`, adresse `127.0.0.1`, port 24872.
- Un message WebSocket = un datagramme. ENet gère pertes, ordre et maintien de la connexion.
- Contraintes d'Azahar : pseudo de 4 à 20 caractères, différent pour chacun ; identifiant de console
  différent (deux copies du même dossier Azahar sur une machine sont refusées).
- Vérifié (local, Linux) : vrai serveur de salon `azahar-room` (2127) et deux vrais membres (bibliothèque
  réseau d'Azahar), l'un en direct, l'autre par le relais : 300 paquets Wi-Fi de 1200 octets dans chaque
  sens et un message, sans perte. À travers un vrai tunnel Cloudflare (workflow `salon-tunnel`, hôte et
  invité sur la même machine GitHub) : 500 datagrammes de 1200 octets, 0 perte, aller-retour médian 14 ms.
  Vérifié dans le vrai jeu (30/11, main 5580383, macOS, Azahar 2127.0.1, deux jeux sur un même Mac, X hôte,
  Y invité par `coop join -salon`) : les deux consoles dans le salon, chacun voit l'autre dans les Passants en
  ~20 s, combat solo complet (défi, sauvegarde demandée, règles, aperçu des équipes, tours, minuteurs
  identiques, fin, retour à la carte) à 30 images/s, sans désynchronisation. Pas encore vérifié : l'échange
  (bouton grisé par le jeu avec un seul Pokémon), deux ordinateurs éloignés.
- Options `-salon` de `coop host` / `coop join` (vide = désactivé).
- Reprise après coupure (0.7) : l'invité ouvre `/room?s=<session>` (identifiant tiré au hasard par source
  UDP) et refait le lien tout seul s'il tombe ; l'hôte garde 2 min la socket UDP de la session, donc le
  salon voit la même adresse et ENet continue au lieu d'expulser le joueur. Sans `s` (compagnon 0.6), pas
  de reprise. Vérifié avec le vrai `azahar-room` et deux vrais membres : coupure de 3 s au milieu de
  2000 paquets Wi-Fi dans chaque sens, aucun membre sorti, 2000/2000 reçus de chaque côté.

## Images de l'écran d'équipe (0.9)

Lues par `coop` dans le jeu retenu (`jeu.json`) à chaque lancement (package `gameimg`), jamais copiées
ni distribuées. Emplacements vérifiés dans X 1.0 le 30/11 [V] : icônes a/0/9/3 (GARC, LZ11, BCLIM 40x30 à
palette) ; numéro d'icône donné par la table du code du jeu (0x53EA98 dans X et Y 1.0, retrouvée par ses
valeurs connues dans le .code décompressé de l'ExeFS) : œuf ou espèce > 721 = 944, sinon forme connue =
icône de la forme, sinon femelle = icône femelle, sinon icône de base. Écran du bas : a/0/0/2 entrée 1
(paquet à noms). Barres et pastilles : a/2/3/9, un sous-fichier par langue (ja, en, fr, it, de, es, ko).
Objet tenu : a/0/9/7. Positions : pokelist_lower.bclyt (cartes 160x60, centres (-80,85) (80,75) (-80,20)
(80,10) (-80,-45) (80,-55), origine au centre de l'écran, y vers le haut). Outil de contrôle :
`go run ./cmd/romgfx -rom <jeu> -ecran-equipe [-o dossier hors dépôt]`.
Polices (0.9.3) [V] : a/1/8/5@216 = texte courant cbf_std_kujira (cellule 24x30, A4, nom et sexe à 19 px)
et a/1/8/5@3241664 = petite police des chiffres (13x11, RGBA4, blanc cerné de noir dans les pixels ;
niveau, « / » et PV à la taille d'origine ; « N. » absent : dessiné par le plugin). Formats des feuilles
numérotés comme le GPU (11 = A4, 4 = RGBA4). a/1/8/5@2567076 (13x15, LA4) n'est pas celle des cartes.
