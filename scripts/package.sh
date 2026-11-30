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
  cp "$root/docs/DEMARRAGE-RAPIDE.md" "$d/DEMARRAGE-RAPIDE.txt"
  cp -r "$luma" "$d/plugin-optionnel/luma"
  # Fenêtre (si compilée) : à côté de coop sous Windows ; application « Coop XY.app » sous macOS,
  # qui contient coop et le plugin (la fenêtre lance coop en arrière-plan).
  win="$bins/coop-fenetre-$src$ext"
  if [ -f "$win" ]; then
    if [ "$src" = windows-amd64 ]; then
      cp "$win" "$d/Coop XY.exe"
    else
      a="$d/Coop XY.app/Contents"
      mkdir -p "$a/MacOS" "$a/Resources"
      cp "$win" "$a/MacOS/coop-fenetre"
      cp "$bins/coop-$src" "$a/MacOS/coop"
      chmod +x "$a/MacOS/coop-fenetre" "$a/MacOS/coop"
      cp -r "$luma" "$a/Resources/plugin-optionnel-luma"
      mkdir -p "$a/Resources/plugin-optionnel"
      mv "$a/Resources/plugin-optionnel-luma" "$a/Resources/plugin-optionnel/luma"
      sed "s/@VERSION@/$(cat "$root/companion/internal/app/app.go" | sed -n 's/^var AppVersion = "\(.*\)"/\1/p')/" "$root/scripts/Info.plist" > "$a/Info.plist"
    fi
  fi
  (cd "$out" && rm -f "coop-xy-$label.zip" && zip -qr "coop-xy-$label.zip" "coop-xy-$label")
done
ls -la "$out"
