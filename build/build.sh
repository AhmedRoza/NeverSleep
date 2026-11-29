#!/usr/bin/env bash
# Builds NeverSleep.exe for Windows (cross-compiles from Linux/macOS/Windows with Go 1.22+).
# Run from anywhere: bash build/build.sh
set -euo pipefail
cd "$(dirname "$0")/.."
go install github.com/tc-hib/go-winres@latest
"$(go env GOPATH)/bin/go-winres" make --in build/winres/winres.json --out src/rsrc --arch amd64
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o NeverSleep.exe ./src
sha256sum NeverSleep.exe | awk '{print $1"  NeverSleep.exe"}' > NeverSleep.exe.sha256
echo "Built NeverSleep.exe and NeverSleep.exe.sha256 (upload both to a GitHub release)"
