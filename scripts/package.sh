#!/bin/sh
# Assemble les zips pour les joueurs : compagnon + plugin 3GX (optionnel) + guide.
#   scripts/package.sh <dossier des binaires coop-OS-ARCH> <dossier luma (plugins/<TID>/coop.3gx)> <sortie>
# Aucun fichier du jeu n'entre dans les paquets.
set -eu
bins=$1; luma=$2; out=$3
root=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$out"
out=$(cd "$out" && pwd)
for t in windows-amd64:windows darwin-arm64:macos-apple darwin-amd64:macos-intel; do
  src=${t%%:*}; label=${t#*:}
  ext=""; [ "$src" = windows-amd64 ] && ext=".exe"
  d="$out/coop-xy-$label"
  rm -rf "$d"
  mkdir -p "$d/plugin-optionnel"
  cp "$bins/coop-$src$ext" "$d/coop$ext"
  chmod +x "$d/coop$ext"
  cp "$root/docs/GUIDE-TEST-AMI.md" "$d/LISEZMOI.txt"
  cp -r "$luma" "$d/plugin-optionnel/luma"
  (cd "$out" && rm -f "coop-xy-$label.zip" && zip -qr "coop-xy-$label.zip" "coop-xy-$label")
done
ls -la "$out"
