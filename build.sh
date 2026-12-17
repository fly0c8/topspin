#!/bin/sh
# Builds the Windows game and the web version into dist/.
set -e
cd "$(dirname "$0")"
mkdir -p dist/web
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H=windowsgui -s -w" -o dist/topspin.exe .
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o dist/web/topspin.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/index.html dist/web/
echo 'Done: dist/topspin.exe and dist/web (try it with: go run ./tools/serve)'
