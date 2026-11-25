#!/usr/bin/env bash
# Builds the shareable app:
#   dist/LinuxCentre          single self-contained executable
#   dist/LinuxCentre.tar.gz   the same file in an archive (keeps the
#                             "executable" permission when shared via
#                             Dropbox, Drive, email, USB sticks...)
set -euo pipefail
source "$(dirname "$0")/env.sh"
cd "$ROOT"
VERSION="${VERSION:-1.2.0}"
mkdir -p dist
go run ./cmd/mkicon
go test ./internal/... >/dev/null
go build -tags "$GOTAGS" -trimpath -ldflags "-s -w -X main.version=$VERSION" -o dist/LinuxCentre .
chmod 755 dist/LinuxCentre
tar -C dist -czf dist/LinuxCentre.tar.gz LinuxCentre
rm -f dist/linux-centre
echo "» dist/LinuxCentre         $(du -h dist/LinuxCentre | cut -f1)"
echo "» dist/LinuxCentre.tar.gz  $(du -h dist/LinuxCentre.tar.gz | cut -f1)"
