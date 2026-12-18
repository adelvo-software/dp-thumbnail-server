#!/bin/bash
# DP Thumbnail Server — Windows release build (run on macOS).
#
#   ./build-release.sh
#
# Builds windows/amd64 + windows/arm64 (pure Go, CGO off), signs the exes,
# builds the per-user NSIS installers (uninstaller signed during makensis),
# signs the installers, verifies everything and assembles dist/:
#
#   dist/dp-thumbnail-server.zip                  ← same asset name as v1.0/v1.1
#        (dp-thumbnail-server.exe, start.bat, DP-Thumbnail-Server-<v>-Setup.exe,
#         README.md, LICENSE, CHANGELOG.md)
#   dist/DP-Thumbnail-Server-<v>-Setup.exe        (amd64 installer)
#   dist/DP-Thumbnail-Server-<v>-arm64-Setup.exe  (Windows on ARM installer)
#   dist/dp-thumbnail-server-arm64.exe            (portable, Windows on ARM)
#   dist/SHA256SUMS.txt
#
# Uploads nothing. Signing: Azure Trusted Signing via jsign + az (as Directors
# Plan). az login is only needed if `az account get-access-token` itself fails.
#
# Traps from other Adelvo builds that this script avoids:
#   - makensis gets ABSOLUTE forward-slash paths (no stale exe in the installer)
#   - the installer is taken by its exact OutFile name, never via ls | grep
#   - build/bin and dist are emptied first
#   - makensis needs a UTF-8 locale (never LC_ALL=C)
#   - proof: inner exe of the installer (7zz x) has the same SHA-256 as the
#     signed portable exe

set -euo pipefail
cd "$(dirname "$0")"
ROOT="$(pwd)"
export LC_ALL=en_US.UTF-8 LANG=en_US.UTF-8

APP=dp-thumbnail-server
VERSION=$(sed -n 's/^const VERSION = "\(.*\)"/\1/p' main.go)
[ -n "$VERSION" ] || { echo "VERSION not found in main.go"; exit 1; }
CN_EXPECTED="Adelvo Software Mathias Schneider"
MSROOT="$ROOT/installer/certs/microsoft-identity-verification-root-2020.pem"
BIN="$ROOT/build/bin"
DIST="$ROOT/dist"
SETUP_AMD64="DP-Thumbnail-Server-${VERSION}-Setup.exe"
SETUP_ARM64="DP-Thumbnail-Server-${VERSION}-arm64-Setup.exe"

step() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
fail() { printf '\033[1;31mERROR: %s\033[0m\n' "$*"; exit 1; }

for t in go jsign az makensis 7zz osslsigncode zip shasum; do
    command -v "$t" >/dev/null || fail "$t not installed"
done

step "DP Thumbnail Server $VERSION"
rm -rf "$BIN" "$DIST"
mkdir -p "$BIN" "$DIST"

step "go vet + tests"
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=arm64 go vet ./...
go test ./...

step "Windows resources (icon, version info, manifest)"
rm -f rsrc_windows_*.syso
go run ./tools/mkwinres "$VERSION"

for ARCH in amd64 arm64; do
    step "go build windows/$ARCH"
    CGO_ENABLED=0 GOOS=windows GOARCH=$ARCH go build -trimpath \
        -ldflags "-s -w -H windowsgui" -o "$BIN/$APP-$ARCH.exe" .
done
rm -f rsrc_windows_*.syso

step "Azure token"
AZ_TS_TOKEN=$(az account get-access-token --resource https://codesigning.azure.net \
    --query accessToken -o tsv 2>/dev/null) || true
[ -n "$AZ_TS_TOKEN" ] || fail "az account get-access-token failed → az login --tenant 469702aa-5e44-40f8-8a61-9b5fa3046ed0"
export AZ_TS_TOKEN

for ARCH in amd64 arm64; do
    step "sign $APP-$ARCH.exe"
    installer/sign-one.sh "$BIN/$APP-$ARCH.exe"
done

for ARCH in amd64 arm64; do
    if [ "$ARCH" = amd64 ]; then OUT="$BIN/$SETUP_AMD64"; else OUT="$BIN/$SETUP_ARM64"; fi
    step "makensis $ARCH → $(basename "$OUT")"
    SIGN_COPY_TO="$BIN/uninstall-$ARCH.exe" makensis -V2 -INPUTCHARSET UTF8 \
        -DVERSION="$VERSION" -DARCH="$ARCH" \
        -DBIN="$BIN/$APP-$ARCH.exe" \
        -DOUTFILE="$OUT" \
        -DICON="$ROOT/assets/icon.ico" \
        -DDOCDIR="$ROOT" \
        -DSIGNSCRIPT="$ROOT/installer/sign-one.sh" \
        installer/dp-thumbnail-server.nsi
    [ -f "$OUT" ] || fail "installer not created: $OUT"
    step "sign $(basename "$OUT")"
    installer/sign-one.sh "$OUT"
done

step "verify"
check_sig() {
    local f="$1" out
    # macOS has no Microsoft Identity Verification Root CA 2020 → pass it explicitly
    out=$(osslsigncode verify -CAfile "$MSROOT" -TSA-CAfile "$MSROOT" -in "$f" 2>&1) || { echo "$out"; fail "signature invalid: $f"; }
    echo "$out" | grep -q "^Signature verification: ok" || { echo "$out"; fail "signature not ok: $f"; }
    echo "$out" | grep -q "Timestamp Server Signature verification: ok" || { echo "$out"; fail "timestamp not ok: $f"; }
    echo "$out" | grep -q "Subject:.*CN=${CN_EXPECTED}" || { echo "$out"; fail "wrong signer: $f"; }
    echo "  signed OK  $(basename "$f")  (CN=${CN_EXPECTED})"
}
VERIFY="$ROOT/build/verify"
rm -rf "$VERIFY"
for ARCH in amd64 arm64; do
    if [ "$ARCH" = amd64 ]; then OUT="$BIN/$SETUP_AMD64"; else OUT="$BIN/$SETUP_ARM64"; fi
    check_sig "$BIN/$APP-$ARCH.exe"
    check_sig "$OUT"
    mkdir -p "$VERIFY/$ARCH"
    7zz x -y -bso0 -bsp0 -o"$VERIFY/$ARCH" "$OUT"
    INNER="$VERIFY/$ARCH/$APP.exe"
    [ -f "$INNER" ] || fail "no $APP.exe inside $(basename "$OUT")"
    A=$(shasum -a 256 "$INNER" | cut -d' ' -f1)
    B=$(shasum -a 256 "$BIN/$APP-$ARCH.exe" | cut -d' ' -f1)
    [ "$A" = "$B" ] || fail "inner exe ($A) != signed portable exe ($B) for $ARCH"
    echo "  inner exe == portable exe  $ARCH  $A"
    # uninstaller as signed by !uninstfinalize during makensis
    [ -f "$BIN/uninstall-$ARCH.exe" ] || fail "uninstaller was not signed during makensis ($ARCH)"
    check_sig "$BIN/uninstall-$ARCH.exe"
    if [ -f "$VERIFY/$ARCH/uninstall.exe" ]; then   # as 7-Zip sees it inside the installer
        check_sig "$VERIFY/$ARCH/uninstall.exe"
        [ "$(shasum -a 256 < "$VERIFY/$ARCH/uninstall.exe")" = "$(shasum -a 256 < "$BIN/uninstall-$ARCH.exe")" ] \
            || fail "uninstaller inside installer differs from the signed one ($ARCH)"
    fi
    LC_ALL=C grep -c "v${VERSION}" "$INNER" >/dev/null || fail "version $VERSION not in inner exe"
done

step "assemble dist/"
cp "$BIN/$SETUP_AMD64" "$DIST/"
cp "$BIN/$SETUP_ARM64" "$DIST/"
cp "$BIN/$APP-arm64.exe" "$DIST/$APP-arm64.exe"
STAGE="$ROOT/build/zip"
rm -rf "$STAGE"; mkdir -p "$STAGE"
cp "$BIN/$APP-amd64.exe" "$STAGE/$APP.exe"
cp start.bat README.md LICENSE CHANGELOG.md "$STAGE/"
cp "$BIN/$SETUP_AMD64" "$STAGE/"
(cd "$STAGE" && zip -X -q "$DIST/$APP.zip" "$APP.exe" start.bat "$SETUP_AMD64" README.md LICENSE CHANGELOG.md)
(cd "$DIST" && shasum -a 256 "$APP.zip" "$SETUP_AMD64" "$SETUP_ARM64" "$APP-arm64.exe" > SHA256SUMS.txt)

step "done"
ls -la "$DIST"
unzip -l "$DIST/$APP.zip"
cat "$DIST/SHA256SUMS.txt"
