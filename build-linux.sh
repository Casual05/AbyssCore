#!/bin/sh
# Native Linux x86-64 build. Windows hosts should use build-linux.ps1.
set -eu
cd "$(dirname "$0")"
if [ "$(uname -s)" != Linux ] || [ "$(uname -m)" != x86_64 ]; then
    echo 'Run this script on Linux x86-64.' >&2
    exit 1
fi
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
mkdir -p .tools release/linux-x64
if [ ! -d node_modules ]; then npm ci; fi
npm run build
go test -buildvcs=false -count=1 .
go vet -buildvcs=false .
go build -buildvcs=false -trimpath -ldflags="-s -w" -o release/linux-x64/AbyssCore .
go run -buildvcs=false ./scripts/package-linux.go
