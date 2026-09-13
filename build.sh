#!/usr/bin/env bash
#
# Build what dev.sh expects to find.
#
#   ./build.sh              all three
#   ./build.sh ws           just the DSP service
#   ./build.sh api ui       any combination, in any order
#   ./build.sh --test       build, then run each target's own test gate
#   ./build.sh -n           print the commands without running them
#
# The three targets and what each produces - these exact paths are what dev.sh
# checks for before it will start anything:
#
#   ws    ~/xkl-ws/build/xkl-ws          C++/Drogon, cmake
#   api   api/xkl-workshop               Go
#   ui    ui/build/                      SvelteKit, static
#
# `ui` is NOT needed to run the stack in development: dev.sh serves the SPA
# through Vite, which compiles on demand. Build it to check that it still
# compiles, or to produce the static output for deployment.
#
set -uo pipefail

WORKSHOP=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
WS_DIR=${WS_DIR:-$HOME/xkl-ws}
JOBS=${JOBS:-$(nproc 2>/dev/null || echo 4)}

c_ws=$'\033[36m'; c_api=$'\033[35m'; c_ui=$'\033[32m'
c_warn=$'\033[33m'; c_err=$'\033[31m'; c_ok=$'\033[32m'; c_off=$'\033[0m'

want_test=0
dry_run=0
targets=()

for arg in "$@"; do
	case $arg in
		ws|api|ui)   targets+=("$arg") ;;
		-t|--test)   want_test=1 ;;
		-n|--dry-run) dry_run=1 ;;
		# The header comment IS the help, read from line 2 up to the first
		# line that is not a comment - so the two cannot drift, and adding a
		# paragraph above does not silently truncate it.
		-h|--help)
			awk 'NR>1 { if ($0 !~ /^#/) exit; sub(/^# ?/, ""); print }' "${BASH_SOURCE[0]}"
			exit 0 ;;
		*)
			printf '%sbuild: unknown argument %s%s\n' "$c_err" "$arg" "$c_off" >&2
			printf '       expected ws, api, ui, --test, --dry-run or --help\n' >&2
			exit 2
			;;
	esac
done
(( ${#targets[@]} )) || targets=(ws api ui)

# bun lives in ~/.bun/bin, which is on the INTERACTIVE path and not on a
# script's. Running this from an editor, a hook or another script would
# otherwise fail with "bun: not found" on a machine where bun is installed and
# works.
BUN=${BUN:-$(command -v bun || echo "$HOME/.bun/bin/bun")}

failed=()

# Every command goes through here, so --dry-run shows exactly what would run
# and the log shows exactly what did. `cd` in a subshell: a failed build must
# not leave the next target starting from the wrong directory.
run() {
	local dir=$1; shift
	printf '   %s$ %s%s\n' "$c_warn" "$*" "$c_off"
	(( dry_run )) && return 0
	( cd "$dir" && "$@" )
}

step() {
	local name=$1 colour=$2
	printf '\n%s=== %s ===%s\n' "$colour" "$name" "$c_off"
}

build_ws() {
	step ws "$c_ws"
	[[ -d $WS_DIR ]] || { printf '%s   %s does not exist%s\n' "$c_err" "$WS_DIR" "$c_off"; return 1; }
	# Configure only when there is no cache. cmake --build re-runs the
	# configure step by itself whenever CMakeLists.txt is newer, so doing it
	# unconditionally here would only add a second to every build.
	if [[ ! -e $WS_DIR/build/CMakeCache.txt ]]; then
		run "$WS_DIR" cmake -S . -B build || return 1
	fi
	run "$WS_DIR" cmake --build build -j "$JOBS" || return 1
	(( want_test )) && { run "$WS_DIR" ./tests/run-all.sh || return 1; }
	return 0
}

build_api() {
	step api "$c_api"
	run "$WORKSHOP/api" go build -o xkl-workshop . || return 1
	if (( want_test )); then
		run "$WORKSHOP/api" go test ./... || return 1
		run "$WORKSHOP/api" go vet ./... || return 1
		# gofmt reports by printing names and still exits 0, so a plain call
		# would pass silently on unformatted code.
		local unformatted
		unformatted=$( (( dry_run )) && echo || (cd "$WORKSHOP/api" && gofmt -l .) )
		if [[ -n $unformatted ]]; then
			printf '%s   gofmt: %s%s\n' "$c_err" "$unformatted" "$c_off"
			return 1
		fi
	fi
	return 0
}

build_ui() {
	step ui "$c_ui"
	[[ -x $BUN ]] || command -v "$BUN" >/dev/null || {
		printf '%s   bun not found (tried %s) - set BUN=/path/to/bun%s\n' \
			"$c_err" "$BUN" "$c_off"; return 1; }
	[[ -d $WORKSHOP/ui/node_modules ]] || run "$WORKSHOP/ui" "$BUN" install || return 1
	run "$WORKSHOP/ui" "$BUN" run build || return 1
	if (( want_test )); then
		run "$WORKSHOP/ui" "$BUN" run test || return 1
		run "$WORKSHOP/ui" "$BUN" run lint || return 1
	fi
	return 0
}

for t in "${targets[@]}"; do
	case $t in
		ws)  build_ws  || failed+=(ws) ;;
		api) build_api || failed+=(api) ;;
		ui)  build_ui  || failed+=(ui) ;;
	esac
done

echo
if (( ${#failed[@]} )); then
	printf '%sbuild: FAILED - %s%s\n' "$c_err" "${failed[*]}" "$c_off" >&2
	exit 1
fi
if (( dry_run )); then
	printf '%sbuild: nothing run (--dry-run)%s\n' "$c_warn" "$c_off"
	exit 0
fi
printf '%sbuild: ok - %s%s\n' "$c_ok" "${targets[*]}" "$c_off"
# Named, not just counted: "built ws" and "built the thing dev.sh will start"
# are the same claim only if these paths are the ones dev.sh checks.
for t in "${targets[@]}"; do
	case $t in
		ws)  printf '   %s\n' "$WS_DIR/build/xkl-ws" ;;
		api) printf '   %s\n' "$WORKSHOP/api/xkl-workshop" ;;
		ui)  printf '   %s\n' "$WORKSHOP/ui/build/" ;;
	esac
done
