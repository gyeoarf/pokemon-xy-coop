#!/bin/sh
# Assemble les zips pour les joueurs : compagnon + plugin 3GX (optionnel) + guide.
#   scripts/package.sh <dossier des binaires coop-OS-ARCH> <dossier luma (plugins/<TID>/coop.3gx)> <sortie>
# Aucun fichier du jeu n'entre dans les paquets.
set -eu
bins=$1; luma=$2; out=$3
root=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$out"
out=$(cd "$out" && pwd)
ver=$(sed -n 's/^var AppVersion = "\(.*\)"/\1/p' "$root/companion/internal/app/app.go")
# Dans chaque dossier : « Coop XY » (la seule chose à ouvrir), LISEZMOI.txt (une page), et « fichiers »
# (programme coop pour le terminal, plugin, aide détaillée), où la fenêtre va chercher ce qu'il lui faut.
# CIBLES (facultatif) : seulement ces paquets, ex. CIBLES=windows (zip Windows sans attendre le Mac).
for t in windows-amd64:windows darwin-arm64:macos-apple darwin-amd64:macos-intel; do
  case " ${CIBLES:-windows macos-apple macos-intel} " in *" ${t#*:} "*) ;; *) continue;; esac
  src=${t%%:*}; label=${t#*:}
  ext=""; [ "$src" = windows-amd64 ] && ext=".exe"
  d="$out/coop-xy-$label"
  rm -rf "$d"
  f="$d/fichiers"
  mkdir -p "$f/plugin-optionnel"
  cp "$bins/coop-$src$ext" "$f/coop$ext"
  chmod +x "$f/coop$ext"
  sed "s/@VERSION@/$ver/g" "$root/docs/LISEZMOI.md" > "$d/LISEZMOI.txt"
  cp "$root/docs/GUIDE-TEST-AMI.md" "$f/aide-detaillee.txt"
  cp -r "$luma" "$f/plugin-optionnel/luma"
  # Fenêtre (si compilée) : « Coop XY.exe » sous Windows ; application « Coop XY.app » sous macOS,
  # qui contient coop et le plugin (la fenêtre lance coop en arrière-plan).
  win="$bins/coop-fenetre-$src$ext"
  if [ -f "$win" ]; then
    if [ "$src" = windows-amd64 ]; then
      cp "$win" "$d/Coop XY.exe"
    else
      a="$d/Coop XY.app/Contents"
      mkdir -p "$a/MacOS" "$a/Resources/plugin-optionnel"
      cp "$win" "$a/MacOS/coop-fenetre"
      cp "$bins/coop-$src" "$a/MacOS/coop"
      chmod +x "$a/MacOS/coop-fenetre" "$a/MacOS/coop"
      cp -r "$luma" "$a/Resources/plugin-optionnel/luma"
      sed "s/@VERSION@/$ver/" "$root/scripts/Info.plist" > "$a/Info.plist"
    fi
  else # sans fenêtre : coop en vue
    mv "$f/coop$ext" "$f/plugin-optionnel" "$d/"
  fi
  (cd "$out" && rm -f "coop-xy-$label.zip" && zip -qr "coop-xy-$label.zip" "coop-xy-$label")
done
ls -la "$out"
