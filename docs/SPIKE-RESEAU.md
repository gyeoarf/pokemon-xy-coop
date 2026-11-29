# Spike réseau : compagnon + tunnel Cloudflare rapide

Date : 2026-11-29. Légende : **[V]** vérifié (test ou source lue), **[H]** hypothèse à confirmer.

## Question posée

Sans serveur central, l'hôte peut-il héberger la partie et la rendre joignable par un simple
lien, entre Windows et macOS, avec une latence compatible avec une synchro de position ?

## Ce qui a été construit (`companion/`, Go, un seul exécutable par système)

- `coop host` : serveur WebSocket intégré (hub en étoile, 4 joueurs max) + tunnel Cloudflare
  rapide lancé automatiquement (`cloudflared` téléchargé tout seul au premier lancement, sans
  compte). Affiche un lien `https://xxxx.trycloudflare.com` à envoyer à l'ami.
  `-direct` : pas de tunnel, l'ami utilise l'adresse Tailscale/ZeroTier de l'hôte.
- `coop join <lien>` : client, reconnexion automatique avec délai croissant.
- `coop bench` : mesure aller-retour, aller simple A→B, pertes, reconnexions.
- Protocole versionné (`docs/PROTOCOLE.md`) : `hello`/`welcome` (refus si version différente),
  `state` (zone, position, orientation, animation, stylet ; peut être perdu, le suivant remplace),
  `event` (fiable, numéroté, journalisé).
- Journal d'événements (registre du Soul Link) : chaque joueur garde une copie sur disque.
  À la connexion, chacun annonce ce qu'il connaît et reçoit ce qui lui manque. Test automatique :
  des événements créés hors ligne sont bien resynchronisés.

## Résultats mesurés (GitHub Actions, 5 minutes, 20 états/s par joueur)

| Scénario | Aller-retour joueur ↔ hôte | Pertes | Reconnexions |
|---|---|---|---|
| Même machine Windows, via tunnel | p50 6 ms, p95 8 ms, max 22 ms | 0 % (5 995/5 995) | 0 |
| Même machine Linux, via tunnel | p50 20 ms, p95 22 ms, max 31 ms | 0 % (6 000/6 000) | 0 |
| Invité Windows → hôte macOS, via tunnel | p50 56 ms, p95 59 ms, max 72 ms | 0 | 0 |
| Invité macOS → hôte Windows, via tunnel | p50 60 ms, p95 62 ms, max 237 ms | 0 | 0 |

[V] Le WebSocket passe par un tunnel rapide sans réglage, dans les deux sens Windows ↔ macOS.
Les runners Windows et macOS de GitHub sont dans des centres de données différents : ces
chiffres incluent un vrai trajet internet.

[V] Sur macOS, le tout nouveau sous-domaine `trycloudflare.com` n'était pas résolu par le DNS
du système pendant plus d'une minute (cache négatif). Correctif : résolution de secours par
1.1.1.1 / 8.8.8.8 dans `internal/netx`, et 3 s d'attente avant le premier essai.

## Limites connues

- [V, doc Cloudflare] Les tunnels rapides sont faits pour tester : pas de garantie de
  disponibilité, 200 requêtes simultanées au plus, pas de SSE. Une seule connexion WebSocket
  par joueur, donc très loin de la limite.
- [V] Le lien change à chaque lancement de l'hôte : il faut le renvoyer à l'ami à chaque partie.
- [H] Un réseau d'entreprise ou d'école peut bloquer `trycloudflare.com` : utiliser `-direct`
  avec Tailscale ou ZeroTier.
- [H] Endurance au-delà de 30 minutes non encore mesurée (job `endurance` du workflow).

## Comment refaire le test

Onglet Actions du dépôt → `tunnel-test` → *Run workflow* (durée et endurance réglables).
En local : `coop bench -tunnel` (même machine) ou `coop host` d'un côté et
`coop bench -join <lien>` de l'autre.
