# Spike 1 : plugin 3GX minimal

Date : 2026-11-29. Légende : **[V]** vérifié (test ou source lue), **[H]** hypothèse à confirmer.

## Question posée

Un plugin 3GX (CTRPluginFramework) peut-il, sous Azahar, dessiner sur les deux écrans
et parler à un programme local (le compagnon) sur le même ordinateur ?

## Ce qui a été construit

- `plugin/` : plugin CTRPF, construit par `docker/plugin.Dockerfile` (image devkitARM figée par
  empreinte, 3gxtool et CTRPF compilés depuis les sous-modules `third_party/`). La CI `build.yml`
  produit `coop-release.3gx` à chaque push.
- Dessin : bandeau d'état en haut (état du lien et aller-retour en ms), panneau en bas avec un
  repère « ami » (position envoyée par le compagnon) et une barre animée.
- Lien local : TCP vers `127.0.0.1:47810`, protocole texte ligne par ligne (voir `PROTOCOLE.md`).
  Le plugin appelle directement le service `soc:U` (couche `MiniSoc`), sans la pile socket de libctru.

## Résultats

| Point | Statut | Détail |
|---|---|---|
| Construction reproductible | [V] | Docker local et GitHub Actions, même image figée. |
| Chargement du plugin par Azahar | [V] | Testé ici avec Azahar compilé depuis les sources et une petite appli de test (pas de fichier du jeu). Fichier `luma/plugins/default.3gx` ou `luma/plugins/<TitleID>/`. |
| `soc:U` depuis le plugin atteint le loopback de l'ordinateur | [V] | Azahar émule `soc:U` avec les sockets de l'hôte : `127.0.0.1` dans le plugin = l'ordinateur. |
| Échanges plugin ↔ compagnon | [V] | HELLO, PING/PONG chaque seconde, lignes TOP/BOT/MARK/NOTIFY reçues. Une seule connexion tenue 40 à 60 s sans coupure (44 et 69 PING reçus). |
| Dessin à l'écran (OSD) sur les deux écrans | [V] | Vérifié par le fil voisin dans Pokémon X 1.0 sur le Mac (Azahar 2127.0.1, macOS arm64) : bandeau et panneau affichés, aucun scintillement sur 8 captures, jeu à 30 images/s. Pas vérifiable ici (CTRPF s'accroche à du code du SDK absent de l'appli de test). |
| Mise en page | [V] | Le premier bandeau cachait les bulles de dialogue (haut gauche) et le panneau la croix du menu X : remplacés par une ligne en haut à droite et un panneau replié par défaut (version 0.4, pas encore revue dans le jeu). |
| Plugin + pilote RPC ensemble | [V] | Le pont local accepte plusieurs clients (branche du fil voisin) ; vérifié ici, plugin et pilote reliés en même temps sans coupure. Accents retirés des lignes envoyées (la police du plugin ne les rend pas). |
| Azahar sous Windows | [V] | Workflow `azahar-reel` : vrai Azahar 2127.0.1 (Windows, rendu logiciel Mesa), vrai plugin (variante homebrew), appli de test : plugin chargé, relié au compagnon (PING chaque seconde pendant 90 s), serveur RPC joignable. Sans ROM, donc sans dessin. |
| Menu CTRPF (Select) et entrées | [H] | Même raison, à vérifier dans le jeu. |

## Pièges rencontrés (et corrigés)

1. **Mémoire** [V] : avec `MemorySize: 2MiB` le plugin s'arrête faute de mémoire. Passé à 5 Mio.
2. **`UseGameHidMemory`** [V] : le crochet HID de CTRPF plante hors d'un vrai jeu. Désactivé
   (le plugin lit les touches par son propre service HID ; à réévaluer dans le jeu).
3. **`InitializeSockets`** [V] : `svcCreateMemoryBlock` refuse une adresse du tas du plugin
   (`0xE0A01BF5`). Avec l'adresse 0, le noyau fournit la mémoire et l'initialisation passe.
   Sans cette étape, `connect` échoue.
4. **Fausse instabilité** [V] : des connexions qui se remplaçaient toutes les 200 ms venaient
   d'une vingtaine d'émulateurs restés ouverts pendant mes essais, chacun avec le plugin.
   Avec un seul émulateur, le lien est stable. Le compagnon garde la règle « le plus récent gagne ».

## Journal de diagnostic

Le plugin écrit des lignes `COOP …` via `svcOutputDebugString`. Dans Azahar, filtre de journal
`*:Info Debug.Emulated:Debug` (Émulation > Configurer > Débogage), puis lire `azahar_log.txt`.
Côté compagnon : `COOP_DEBUG_BRIDGE=1 coop host` affiche chaque ligne reçue du plugin.

## Test à faire sur le Mac (avec le vrai jeu)

1. Copier `coop-release.3gx` dans `sdmc/luma/plugins/0004000000055D00/` (X) et
   `.../0004000000055E00/` (Y), cocher « Enable 3GX plugin loader ».
2. Lancer `coop host -direct` puis le jeu. Attendu : bandeau en haut « compagnon OK | n ms »,
   panneau en bas, notification « Coop XY chargé ».
3. Si rien ne s'affiche : lire les lignes `COOP` du journal (le plugin démarre-t-il ? le lien
   se fait-il ?) pour séparer un problème de dessin d'un problème de lien.

## Conséquences des spikes 2 et 3 (fil « Lire la position et afficher un fantôme »)

Le fil voisin lit déjà zone, position, orientation et marche/course à 30 Hz par le RPC d'Azahar
(mêmes adresses X 1.0 et Y 1.0) et pilote un PNJ fantôme. Ses limites orientent le plugin :

1. **Écritures calées sur l'image** : le RPC écrit « quand il peut », d'où le glissement.
   Le plugin peut écrire la position du fantôme à chaque image (crochet de rendu CTRPF).
2. **Animation de marche** : non déclenchable par simple écriture mémoire. Il faudra appeler
   la fonction du jeu qui lance l'animation, ce que seul un plugin peut faire (crochet de code).
3. **Modèle du héros** : l'échange de modèle marche environ 1 fois sur 5. Même approche :
   appeler le chargeur de modèle du jeu depuis le plugin.

Le message réseau `state` porte déjà `zone`, `pos`, `dir`, `anim` ; on y ajoute l'état
marche/course (champ `anim`) au rythme de 30 Hz, ce que le tunnel supporte largement (voir
`SPIKE-RESEAU.md`).
