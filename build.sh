#!/bin/bash
# Quick UNSIGNED Windows build for testing (run on Mac/Linux).
# Release builds (signed exe + installer + dp-thumbnail-server.zip): ./build-release.sh
set -e
cd "$(dirname "$0")"
VERSION=$(sed -n 's/^const VERSION = "\(.*\)"/\1/p' main.go)
echo "Building DP Thumbnail Server $VERSION for Windows (unsigned)..."
go run ./tools/mkwinres "$VERSION"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o dp-thumbnail-server.exe .
rm -f rsrc_windows_*.syso
echo "Done: dp-thumbnail-server.exe (tray app; start.bat or --console = console mode)"
