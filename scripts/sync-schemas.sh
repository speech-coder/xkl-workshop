#!/usr/bin/env bash
#
# Copies what xkl-workshop uses from the xkl-schemas repository (a sibling folder: ../xkl-schemas, or $XKL_SCHEMAS) into
# this one, where it is committed so that the Go build and its tests need nothing outside this repository:
#
#   xkl-schemas/json/*.schema.json          -> api/schemas/data/                  (embedded: the document validator)
#   xkl-schemas/fixtures/                   -> api/schemas/fixtures/              (the conformance fixtures the Go tests run)
#   xkl-schemas/annotation-schemas/*.yaml   -> api/annotation/shipped/            (embedded: the schemas that ship)
#
# The destinations mirror the sources exactly: a file that is gone from xkl-schemas is removed here. `go test ./schemas`
# fails if they differ from xkl-schemas when it is beside this repository (api/schemas/drift_test.go), so forgetting to run
# this is a red test. Change a schema in xkl-schemas, never here.
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
src=${XKL_SCHEMAS:-$here/../xkl-schemas}
[[ -d $src/json && -d $src/fixtures && -d $src/annotation-schemas ]] || { echo "no xkl-schemas at $src (set XKL_SCHEMAS)" >&2; exit 1; }
mirror() { # mirror <from> <to> <glob...>: make <to> hold exactly the files of <from> that match, or change nothing
	local from=$1 to=$2; shift 2
	local stage; stage=$(mktemp -d)
	# copied aside first, so a failed copy, or a source with nothing matching, leaves what is here as it was
	(cd "$from" && find . -type f \( "$@" \) -print0) | while IFS= read -r -d '' f; do
		mkdir -p "$stage/$(dirname "$f")"; cp "$from/$f" "$stage/$f"
	done
	if [[ -z $(find "$stage" -type f -print -quit) ]]; then rm -rf "$stage"; echo "nothing matching $* under $from; $to left as it was" >&2; exit 1; fi
	rm -rf "$to"; mkdir -p "$(dirname "$to")"; mv "$stage" "$to"; chmod 755 "$to"
}
mirror "$src/json" "$here/api/schemas/data" -name '*.schema.json'
mirror "$src/fixtures" "$here/api/schemas/fixtures" -name '*.json'
mirror "$src/annotation-schemas" "$here/api/annotation/shipped" -name '*.yaml'
echo "synced from $src ($(git -C "$src" rev-parse --short HEAD 2>/dev/null || echo unknown))"
