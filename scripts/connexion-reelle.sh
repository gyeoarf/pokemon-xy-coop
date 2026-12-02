#!/usr/bin/env bash
# Cas limites de connexion à travers un VRAI tunnel Cloudflare (Linux, sans jeu) :
#   1. hôte + invité connectés par le lien trycloudflare ;
#   2. l'hôte plante (kill -9) : cloudflared lui survit-il, que voit l'invité ?
#   3. cloudflared arrêté aussi : que renvoie le lien mort (code HTTP, DNS) ?
#   4. l'hôte relance : nouveau lien ? l'invité, resté sur l'ancien, revient-il ?
#   5. l'invité perd le réseau sans fermeture (paquets jetés par iptables) puis le retrouve.
# Usage : scripts/connexion-reelle.sh ./coop   (écrit un résumé dans resume.md)
set -u
COOP=${1:-./coop}
W=$(mktemp -d)
R=resume.md
: > "$R"
say() { echo "$*"; echo "$*" >> "$R"; }
waitfile() { for _ in $(seq 1 120); do [ -s "$1" ] && return 0; sleep 1; done; return 1; }
waitlog() { for _ in $(seq 1 "$3"); do grep -q "$2" "$1" 2>/dev/null && return 0; sleep 1; done; return 1; }
code() { curl -s -o /dev/null -w "%{http_code}" --max-time 10 "$1" 2>&1 || true; }

start_host() { # $1 = suffixe
  COOP_DATA_DIR=$W/hote "$COOP" host -no-bridge -name Hote -salon "" -link-file "$W/lien$1" < /dev/null > "$W/hote$1.log" 2>&1 &
  echo $! > "$W/hote.pid"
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
orph=$(pgrep -f "cloudflared tunnel" | wc -l)
say "- 2. hôte tué (kill -9) : cloudflared encore en vie : $orph processus ; lien 1 → HTTP $(code "$L1/healthz")"
if waitlog "$W/ami.log" "quitté la partie\|Connexion à la partie perdue" 40; then
  say "  invité averti en $(( $(date +%s) - t0 )) s : « $(grep -m1 "quitté la partie\|Connexion à la partie perdue" "$W/ami.log" | cut -c10-) »"
else say "  invité PAS averti en 40 s"; fi

# 3. lien mort
pkill -f "cloudflared tunnel"; sleep 5
say "- 3. cloudflared arrêté : lien 1 → HTTP $(code "$L1/healthz") après 5 s"
sleep 25
say "  après 30 s : HTTP $(code "$L1/healthz") ; curl : $(curl -sS -o /dev/null --max-time 10 "$L1/healthz" 2>&1 | head -1)"
say "  dernière erreur vue par l'invité : $(grep -i "erreur\|refus\|quitté" "$W/ami.log" | tail -1 | cut -c10-)"

# 4. relance de l'hôte
start_host 2
waitfile "$W/lien2" || say "ÉCHEC : pas de 2e lien"
L2=$(tr -d '\n' < "$W/lien2")
say "- 4. hôte relancé : lien 2 = $L2 (identique au 1 : $([ "$L1" = "$L2" ] && echo oui || echo non))"
if waitlog "$W/ami.log" "connecté (.*" 5 && [ "$(grep -c "connecté (" "$W/ami.log")" -ge 2 ]; then say "  invité revenu seul : OUI"; else
  sleep 30
  n=$(grep -c "connecté (" "$W/ami.log")
  say "  invité revenu seul en 35 s : $([ "$n" -ge 2 ] && echo OUI || echo NON)"
fi
kill "$AMI" 2>/dev/null; sleep 1

# 5. coupure silencieuse de l'invité (paquets du tunnel jetés, rien de fermé)
COOP_DATA_DIR=$W/ami "$COOP" join -no-bridge -name Ami -salon "" "$L2" < /dev/null > "$W/ami2.log" 2>&1 &
AMI=$!
if waitlog "$W/ami2.log" "connecté (" 60; then
  # L'invité parle au tunnel en 443 ; le cloudflared de l'hôte parle à Cloudflare en 7844 : jeter le
  # 443 dans les deux sens coupe l'invité seul, sans rien fermer.
  sudo iptables -I OUTPUT -p tcp --dport 443 -j DROP 2>/dev/null && sudo iptables -I INPUT -p tcp --sport 443 -j DROP && SUDO_OK=1 || SUDO_OK=0
  if [ "$SUDO_OK" = 1 ]; then
    t0=$(date +%s)
    if waitlog "$W/hote2.log" "ne répond plus\|joueur parti" 40; then say "- 5. coupure muette : l'hôte voit l'invité partir en $(( $(date +%s) - t0 )) s"; else say "- 5. coupure muette : l'hôte ne voit RIEN en 40 s"; fi
    if waitlog "$W/ami2.log" "Connexion à la partie perdue\|quitté la partie" 30; then say "  l'invité le voit en $(( $(date +%s) - t0 )) s"; else say "  l'invité ne voit RIEN"; fi
    sudo iptables -D OUTPUT -p tcp --dport 443 -j DROP
    sudo iptables -D INPUT -p tcp --sport 443 -j DROP
    t0=$(date +%s)
    before=$(grep -c "connecté (" "$W/ami2.log")
    for _ in $(seq 1 60); do [ "$(grep -c "connecté (" "$W/ami2.log")" -gt "$before" ] && break; sleep 1; done
    say "  réseau revenu : invité reconnecté en $(( $(date +%s) - t0 )) s"
  else say "- 5. iptables indisponible : coupure muette non essayée"; fi
else say "- 5. invité pas connecté au lien 2"; fi
kill "$AMI" "$(cat "$W/hote.pid")" 2>/dev/null
pkill -f "cloudflared tunnel"
for f in "$W"/*.log; do echo "===== $f"; cat "$f"; done
