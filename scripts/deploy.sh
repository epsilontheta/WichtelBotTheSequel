#!/usr/bin/env bash
# Package the current checkout and install it on a server via ssh.
# The server needs systemd; you are asked for the sudo password there.
#
# Usage: scripts/deploy.sh [user@]host   (SKIP_TESTS=1 to skip tests)

set -euo pipefail

HOST="${1:?usage: $0 [user@]host}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

"$ROOT/scripts/package.sh"
# same name as package.sh produces
VERSION="$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo unknown)"
NAME="wichtelbot-$VERSION-$(go env GOOS)-$(go env GOARCH)"
PKG="$ROOT/dist/$NAME.tar.gz"

echo "uploading $NAME to $HOST ..."
scp "$PKG" "$HOST:/tmp/$NAME.tar.gz"

# -t: sudo needs a terminal for the password prompt
ssh -t "$HOST" "set -e
	cd /tmp
	rm -rf '$NAME'
	tar xzf '$NAME.tar.gz'
	sudo './$NAME/install.sh'
	rm -rf '$NAME' '$NAME.tar.gz'"
