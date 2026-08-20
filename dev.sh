#!/bin/sh
set -e
cd "$(dirname "$0")"
if [ ! -d web/node_modules ]; then
  (cd web && npm install)
fi
(cd web && npm run dev) &
exec go run .
