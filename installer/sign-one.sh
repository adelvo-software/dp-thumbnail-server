#!/bin/bash
# Signs one Windows file with Azure Trusted Signing (same as Directors Plan).
# Called by build-release.sh and by makensis (!uninstfinalize) for the
# uninstaller. Expects AZ_TS_TOKEN in the environment (build-release.sh
# exports it); falls back to fetching one with az.
set -e
FILE="$1"
[ -f "$FILE" ] || { echo "sign-one: file not found: $FILE" >&2; exit 1; }
if [ -z "${AZ_TS_TOKEN:-}" ]; then
    AZ_TS_TOKEN=$(az account get-access-token --resource https://codesigning.azure.net --query accessToken -o tsv 2>/dev/null)
fi
[ -n "$AZ_TS_TOKEN" ] || { echo "sign-one: no Azure token (az account get-access-token failed)" >&2; exit 1; }
jsign --storetype TRUSTEDSIGNING \
     --keystore "weu.codesigning.azure.net" \
     --storepass "$AZ_TS_TOKEN" \
     --alias "Adelvo/AdelvoPublic" \
     --tsaurl "http://timestamp.acs.microsoft.com" \
     --tsmode RFC3161 \
     --alg SHA-256 \
     --name "DP Thumbnail Server" \
     --url "https://github.com/adelvo-software/dp-thumbnail-server" \
     "$FILE"
# makensis passes the uninstaller via a temp path: keep a copy for verification
if [ -n "${SIGN_COPY_TO:-}" ]; then cp "$FILE" "$SIGN_COPY_TO"; fi
