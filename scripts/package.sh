#!/usr/bin/env bash
# Build and bundle everything a server needs into one tarball:
#   dist/wichtelbot-<version>-<os>-<arch>.tar.gz
#
# The tarball contains the binary, templates, static files, snippets,
# .env.dist, the systemd unit and install.sh. On the server:
#   tar xzf wichtelbot-*.tar.gz && cd wichtelbot-*/ && sudo ./install.sh
#
# Usage: scripts/package.sh   (SKIP_TESTS=1 to skip tests)

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo unknown)"
NAME="wichtelbot-$VERSION-$(go env GOOS)-$(go env GOARCH)"
STAGE="$ROOT/dist/$NAME"

rm -rf "$STAGE"
mkdir -p "$STAGE"

OUT="$STAGE/wichtelbot" "$ROOT/scripts/build.sh"

cp -R templates static "$STAGE/"
cp snippets.json .env.dist "$STAGE/"
cp deploy/wichtelbot.service deploy/install.sh deploy/wichtelctl "$STAGE/"
echo "$VERSION" >"$STAGE/VERSION"

tar -C "$ROOT/dist" -czf "$ROOT/dist/$NAME.tar.gz" "$NAME"
rm -rf "$STAGE"

echo "packaged: dist/$NAME.tar.gz"
