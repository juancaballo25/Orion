#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")"
if [ ! -x dist/orionf ]; then
  printf '%s\n' 'OriónF aún no está compilado. Instala Go, Node.js y npm y ejecuta: make build' >&2
  exit 1
fi
exec ./dist/orionf
