#!/usr/bin/env bash
#
# The checks, in two modes.
#   bash test.sh         quick: the UI's tests, lint and type check, and the Go tests and checks. A minute or two; for while a change is being made.
#   bash test.sh full    quick, then the real window (desktop/check.sh, about five minutes). Once, before a change to ui/, api/ or
#                     desktop/ is pushed. A change to documents alone needs neither.
# Every step runs, and the failed ones are named at the end.
set -uo pipefail
cd "$(dirname "$0")"
mode=${1:-quick}
[[ $mode == quick || $mode == full ]] || { echo "usage: $0 [quick|full]" >&2; exit 2; }
PATH="$HOME/.bun/bin:$PATH"
failed=()
step() { # name, folder, command
	echo "== $1"
	(cd "$2" && eval "$3") || failed+=("$1")
}
# the type errors main already has are listed, not new ones told apart: the count is what to compare. There is no warning
# on main, and the build prints them (an unused style, say), so any is a failure.
# --output machine: the form with the count in capitals, which svelte-check otherwise picks only for some callers
typecheck='out=$(bun x svelte-check --threshold warning --output machine 2>&1); echo "$out" | tail -1; n=$(echo "$out" | grep -o "[0-9]* ERRORS" | cut -d" " -f1); w=$(echo "$out" | grep -o "[0-9]* WARNINGS" | cut -d" " -f1); [[ -n $n && $n -le ${KNOWN_TYPE_ERRORS:-6} && $w == 0 ]] || { echo "$out"; false; }'
# run a check that says what is wrong by printing it: it fails if it prints anything, and shows what
clean() { local out; out=$("$@" 2>&1); local rc=$?; [[ -z $out && $rc == 0 ]] || { echo "$out"; false; }; }
step "ui tests" ui "bun run test"
step "ui lint" ui "bun run lint"
step "ui types" ui "$typecheck"
step "api tests" api "go test ./..."
step "api vet, format, fix" api 'go vet ./... && clean gofmt -l . && clean go fix -diff ./...'
step "desktop tests" desktop "go test -tags desktop,purego ./..."
step "desktop vet, format, fix" desktop 'go vet -tags desktop,purego ./... && clean gofmt -l . && clean go fix -diff -tags desktop,purego ./...'
[[ $mode == full ]] && step "real window" desktop "bash check.sh"
if ((${#failed[@]})); then
	printf 'FAILED: %s\n' "${failed[@]}"
	exit 1
fi
echo "all $mode checks passed"
