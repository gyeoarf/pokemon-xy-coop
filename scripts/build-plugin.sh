#!/usr/bin/env bash
# Compile le plugin 3GX dans une image Docker reproductible.
set -euo pipefail
cd "$(dirname "$0")/.."
git submodule update --init --recursive
docker build -f docker/plugin.Dockerfile -t xycoop-plugin-builder .
docker run --rm -v "$PWD/plugin":/work xycoop-plugin-builder make
ls -la plugin/coop-release.3gx
