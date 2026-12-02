#!/usr/bin/env bash
# Cas limites de connexion à travers un VRAI tunnel Cloudflare (Linux, sans jeu) :
#   1. hôte + invité connectés par le lien trycloudflare ;
#   2. l'hôte plante (kill -9) : que voit l'invité, que répond le lien ?
#   3. l'hôte relance aussitôt : nouveau lien (cloudflared meurt avec coop), l'invité ne revient pas seul
#   4. l'hôte quitte normalement (Ctrl+C) : le lien meurt (code HTTP) ;
#   5. l'hôte relance : nouveau lien, l'invité resté sur l'ancien ne revient pas (attendu) ;
#   6. l'invité perd le réseau sans fermeture (paquets jetés par iptables) puis le retrouve.
# Usage : scripts/connexion-reelle.sh ./coop   (écrit un résumé dans resume.md)
set -u
COOP=${1:-./coop}
W=$(mktemp -d)
R=resume.md
: > "$R"
say() { echo "$*"; echo "$*" >> "$R"; }
waitfile() { for _ in $(seq 1 120); do [ -s "$1" ] && return 0; sleep 1; done; return 1; }
waitlog() { for _ in $(seq 1 "$3"); do grep -q "$2" "$1" 2>/dev/null && return 0; sleep 1; done; return 1; }
count() { grep -c "$2" "$1" 2>/dev/null || true; }
code() { curl -s -o /dev/null -w "%{http_code}" --max-time 10 "$1" 2>&1 || true; }
start_host() { # $1 = numéro
  COOP_DATA_DIR=$W/hote "$COOP" host -no-bridge -name Hote -salon "" -link-file "$W/lien$1" < /dev/null > "$W/hote$1.log" 2>&1 &
  echo $! > "$W/hote.pid"
}
waitback() { # $1 = log, $2 = nombre de connexions avant, $3 = secondes
  for _ in $(seq 1 "$3"); do [ "$(count "$1" "connecté (")" -gt "$2" ] && return 0; sleep 1; done; return 1
}

say "## Connexion réelle par trycloudflare"
start_host 1
waitfile "$W/lien1" || { say "ÉCHEC : pas de lien"; cat "$W/hote1.log"; exit 1; }
L1=$(tr -d '\n' < "$W/lien1")
say "- lien 1 : $L1 (healthz $(code "$L1/healthz"))"
COOP_DATA_DIR=$W/ami "$COOP" join -no-bridge -name Ami -salon "" "$L1" < /dev/null > "$W/ami.log" 2>&1 &
AMI=$!
if waitlog "$W/ami.log" "connecté (" 60; then say "- 1. invité connecté : OUI"; else say "- 1. invité connecté : NON"; fi

# 2. plantage de l'hôte
t0=$(date +%s)
kill -9 "$(cat "$W/hote.pid")"
sleep 2
say "- 2. hôte tué (kill -9) : cloudflared encore là : $(pgrep -c cloudflared || true) ; lien 1 → HTTP $(code "$L1/healthz")"
if waitlog "$W/ami.log" "quitté la partie\|Connexion à la partie perdue" 40; then
  say "  invité averti en $(( $(date +%s) - t0 )) s"
else say "  invité PAS averti en 40 s"; fi

# 3. relance aussitôt
n=$(count "$W/ami.log" "connecté (")
t0=$(date +%s)
start_host 2
waitfile "$W/lien2" || say "ÉCHEC : pas de 2e lien"
L2=$(tr -d '\n' < "$W/lien2")
say "- 3. hôte relancé après plantage : même lien : $([ "$L1" = "$L2" ] && echo OUI || echo "NON ($L2)") ; $(grep -c "repris" "$W/hote2.log") ligne « repris »"
if waitback "$W/ami.log" "$n" 60; then say "  invité revenu seul en $(( $(date +%s) - t0 )) s"; else say "  invité PAS revenu en 60 s"; fi

# 4. arrêt normal
kill -INT "$(cat "$W/hote.pid")"; sleep 4
say "- 4. hôte arrêté normalement : cloudflared encore là : $(pgrep -c cloudflared || true) ; lien → HTTP $(code "$L2/healthz") ; après 20 s : $(sleep 20; code "$L2/healthz")"

# 5. relance après un arrêt normal : nouveau lien attendu
n=$(count "$W/ami.log" "connecté (")
start_host 3
waitfile "$W/lien3" || say "ÉCHEC : pas de 3e lien"
L3=$(tr -d '\n' < "$W/lien3")
say "- 5. relance après arrêt normal : nouveau lien : $([ "$L3" != "$L2" ] && echo OUI || echo NON)"
if waitback "$W/ami.log" "$n" 30; then say "  invité revenu sur l'ancien lien (inattendu)"; else say "  invité pas revenu (attendu : il faut le nouveau lien) ; il lit : « $(grep "quitté la partie" "$W/ami.log" | tail -1 | cut -c10-) »"; fi
kill "$AMI" 2>/dev/null; sleep 1

# 6. coupure silencieuse de l'invité (paquets du tunnel jetés, rien de fermé)
COOP_DATA_DIR=$W/ami "$COOP" join -no-bridge -name Ami -salon "" "$L3" < /dev/null > "$W/ami2.log" 2>&1 &
AMI=$!
if waitlog "$W/ami2.log" "connecté (" 60; then
  # L'invité parle au tunnel en 443 ; le cloudflared de l'hôte parle à Cloudflare en 7844 : jeter le
  # 443 dans les deux sens coupe l'invité seul, sans rien fermer.
  if sudo iptables -I OUTPUT -p tcp --dport 443 -j DROP && sudo iptables -I INPUT -p tcp --sport 443 -j DROP; then
    t0=$(date +%s)
    waitlog "$W/hote3.log" "ne répond plus\|joueur parti" 40 && say "- 6. coupure muette : l'hôte voit l'invité partir en $(( $(date +%s) - t0 )) s" || say "- 6. coupure muette : l'hôte ne voit RIEN en 40 s"
    waitlog "$W/ami2.log" "Connexion à la partie perdue\|quitté la partie" 30 && say "  l'invité le voit avant $(( $(date +%s) - t0 )) s" || say "  l'invité ne voit RIEN"
    sudo iptables -D OUTPUT -p tcp --dport 443 -j DROP
    sudo iptables -D INPUT -p tcp --sport 443 -j DROP
    t0=$(date +%s)
    waitback "$W/ami2.log" 1 60 && say "  réseau revenu : invité reconnecté en $(( $(date +%s) - t0 )) s" || say "  réseau revenu : invité PAS reconnecté en 60 s"
  else say "- 6. iptables indisponible : coupure muette non essayée"; fi
else say "- 6. invité pas connecté au lien 3"; fi
kill "$AMI" 2>/dev/null; kill -INT "$(cat "$W/hote.pid")" 2>/dev/null; sleep 3
pkill cloudflared
for f in "$W"/*.log; do echo "===== $f"; cat "$f"; done
