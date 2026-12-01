# pokemon-xy-coop

Mod coop pour **Pokémon X et Y** (version 1.0) sur l'émulateur **Azahar** : chaque joueur voit
l'autre dans son propre jeu, puis interactions et Soul Link (feuille de route plus bas).

> **Aucun fichier du jeu n'est dans ce dépôt, ni dans les versions publiées.**
> Chacun utilise son propre jeu (dump personnel). Le mod est livré sous forme d'un plugin
> (`.3gx`) et d'un petit programme compagnon.

État : **prototype (spike 1 + test réseau)**. Le plugin dessine par-dessus le jeu sur les deux
écrans et parle au compagnon ; les compagnons se connectent à travers un tunnel Cloudflare.
La lecture de la position du joueur dans le jeu (spike 2) n'est pas encore branchée.

## Comment ça marche

```
 Azahar (jeu + plugin coop.3gx)            Azahar (jeu + plugin coop.3gx)
        │ TCP 127.0.0.1:47810                       │ TCP 127.0.0.1:47810
 compagnon de l'hôte ── WebSocket ── tunnel Cloudflare ── compagnon de l'invité
 (serveur intégré)        (wss://xxxx.trycloudflare.com, sans compte, gratuit)
```

- Le **plugin** tourne dans le jeu (chargeur 3GX intégré à Azahar). Il dessine l'interface coop
  et échange avec le compagnon par une connexion locale.
- Le **compagnon** (`coop`) tourne à côté. Chez l'hôte, il embarque le serveur et ouvre un
  « quick tunnel » Cloudflare : il affiche un lien à envoyer à l'ami. L'invité colle le lien.
  Pas de serveur à louer, pas de port à ouvrir sur la box.
- Secours si le tunnel ne marche pas : `coop host --direct` avec Tailscale ou ZeroTier.

## Essayer avec un ami (prototype de l'étape 1)

Notice d'une page : [docs/LISEZMOI.md](docs/LISEZMOI.md) ; aide détaillée : [docs/GUIDE-TEST-AMI.md](docs/GUIDE-TEST-AMI.md). Les paquets prêts à lancer
(`coop-xy-windows.zip`, `coop-xy-macos-apple.zip`, `coop-xy-macos-intel.zip`) sont produits par
le workflow `build` (artefact `paquets-joueurs`) et publiés sur chaque tag `v*`. Ce prototype
passe par le serveur RPC d'Azahar (`coop` lance le pilote tout seul) ; le plugin 3GX n'est pas requis.

## Installation (joueurs)

1. Télécharger depuis la page *Releases* (ou les artefacts de la dernière compilation) :
   `coop-plugin-sdmc.zip` et le compagnon de votre système :
   `coop-windows-amd64.exe`, `coop-darwin-arm64` (Mac Apple Silicon) ou `coop-darwin-amd64` (Mac Intel).
2. **Plugin** : dans Azahar, *Fichier > Ouvrir le dossier Azahar*, puis copier le dossier
   `sdmc` du zip par-dessus le dossier `sdmc` existant. Le plugin arrive dans
   `sdmc/luma/plugins/0004000000055D00/` (X) et `.../0004000000055E00/` (Y).
3. Dans Azahar : *Émulation > Configurer > Système*, section « 3GX Plugin Loader », cocher
   **« Enable 3GX plugin loader »**.
4. **Compagnon** : double-cliquer dessus, choisir *1) Héberger* ou *2) Rejoindre*.
   - macOS : la première fois, clic droit > *Ouvrir* (le programme n'est pas signé), ou
     `xattr -d com.apple.quarantine coop-darwin-arm64` puis `chmod +x coop-darwin-arm64`.
   - Le compagnon télécharge `cloudflared` (outil officiel de Cloudflare) au premier hébergement.
5. Lancer le jeu. En haut à gauche, le bandeau « Coop XY » passe au vert quand le plugin voit
   le compagnon. Touche **Select** : menu du plugin.

Démo actuelle : touchez l'écran du bas, votre ami voit un repère rose à cet endroit sur son
écran du bas. Tapez une ligne dans la fenêtre du compagnon : elle s'affiche dans le jeu de l'ami.

## Commandes du compagnon

```
coop                       menu
coop host [-name Moi]      héberger (affiche le lien à envoyer)
coop host -direct          héberger sans tunnel (Tailscale/ZeroTier, port 47800)
coop join <lien>           rejoindre
coop bench -tunnel         mesurer la latence à travers un vrai tunnel (1 min)
coop bench -join <lien>    mesurer la latence vers un hôte
```

## Développement

- Plugin : `scripts/build-plugin.sh` (Docker requis ; image devkitARM figée par empreinte,
  CTRPluginFramework et 3gxtool compilés depuis les sous-modules). Sortie : `plugin/coop-release.3gx`.
- Compagnon : Go ≥ 1.24, `cd companion && go test ./... && go build ./cmd/coop`.
- CI : `.github/workflows/build.yml` (plugin + compagnon pour Windows/macOS/Linux) et
  `tunnel-test.yml` (test réel du tunnel sur des machines Windows, macOS et Linux).
- Protocoles : [docs/PROTOCOLE.md](docs/PROTOCOLE.md). Résultats des spikes : [docs/](docs/).

Cloner avec les sous-modules : `git clone --recursive https://github.com/gyeoarf/pokemon-xy-coop`.

## Feuille de route

1. Synchro de position dans l'overworld (spike 2 : trouver zone/position/orientation en mémoire).
2. Interactions : équipe de l'autre, échanges, combats, emotes, chat.
3. Soul Link Nuzlocke géré par le jeu (registre d'événements copié chez chaque joueur).
4. Soul Link randomisé (graine partagée).

## Licences

Code du dépôt : GPL-3.0 (voir `LICENSE`). Sous-modules : CTRPluginFramework et 3gxtool
(licence de The Pixellizer Group), libcwav. `cloudflared` : Apache-2.0, téléchargé à part.
Pokémon est une marque de Nintendo / Creatures / GAME FREAK ; projet de fans sans lien avec eux.
