# Protocoles du mod coop (version 1)

Deux liens distincts :

1. **Lien local** plugin ⇄ compagnon, sur la même machine.
2. **Lien réseau** compagnon ⇄ compagnon, à travers le tunnel (ou en direct).

## 1. Lien local (plugin ⇄ compagnon)

- TCP, le compagnon écoute sur `127.0.0.1:47810`, le plugin se connecte (et se reconnecte
  toutes les 2 s). Sous Azahar, le service réseau émulé `soc:U` utilise directement les
  sockets de l'ordinateur : `127.0.0.1` vu du jeu est la boucle locale de l'ordinateur.
- Texte UTF-8, une commande par ligne, champs séparés par des espaces, 200 caractères max.
- Commande inconnue : ignorée (compatibilité).

Plugin → compagnon

| Ligne | Sens |
|---|---|
| `HELLO <version> <titleid hex 16> <version du jeu>` | à la connexion (X = `0004000000055D00`, Y = `0004000000055E00`) |
| `PING <n>` | chaque seconde, mesure l'aller-retour local |
| `TOUCH <x> <y>` / `TOUCHUP` | stylet sur l'écran du bas (démo du spike 1) |
| *(à venir)* `POS <zone> <x> <y> <z> <dir> <anim>` | position lue dans la mémoire du jeu (spike 2) |
| *(à venir)* `EVT <type> ...` | captures, K.O., changement de zone (étape 3) |

Compagnon → plugin

| Ligne | Sens |
|---|---|
| `PONG <n>` | réponse au ping |
| `TOP <texte>` | ligne d'état de l'écran du haut |
| `BOT <texte>` | ligne d'état de l'écran du bas |
| `MARK <x> <y> <nom>` / `MARK -` | repère de l'ami sur l'écran du bas / le masquer |
| `NOTIFY <texte>` | notification en jeu (5 s) |

Pourquoi du texte : facile à déboguer (`nc 127.0.0.1 47810` simule le compagnon côté plugin,
un script Python simule le plugin côté compagnon), et le débit est minuscule.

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
| `event` | joueur → autres (relayé) | **fiable**, journalisé | `origin`, `n`, `kind`, `at`, `data` |
| `sync_req` | joueur → hôte | — | `known` : demande ce qui manque |
| `ping` / `pong` | joueur ⇄ hôte | — | `t0` (ns, horloge de l'émetteur) |

Règles de version : `v` = version majeure. Différente → `reject` avec un message clair.
Types et champs inconnus : ignorés. On ajoute donc sans casser ; on n'incrémente `v` que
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

À trancher plus tard (étape 3) : qui fait autorité en cas de conflit (deux captures « premières »
sur la même zone à quelques secondes d'écart). Piste : ordre par `(at, origin)` déterministe,
calculé à l'identique chez les deux joueurs à partir du même journal.
