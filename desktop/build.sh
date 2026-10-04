#!/usr/bin/env bash
#
# Builds the SPA, copies it into the shell (desktop/web, git-ignored but for .gitkeep), and
# builds the shell. Linux, no cgo and no GTK headers: see README.md.
set -euo pipefail
cd "$(dirname "$0")"
(cd ../ui && bun install --frozen-lockfile && bun run build)
find web -mindepth 1 ! -name .gitkeep -delete
cp -r ../ui/build/. web/
go build -tags desktop,purego -o xkl-workshop-desktop .
echo "built desktop/xkl-workshop-desktop"
