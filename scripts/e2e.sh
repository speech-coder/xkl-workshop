#!/usr/bin/env bash
#
# Browser tests of the cloud shape: starts `AUTH=1 ./dev.sh` with two fresh e-mail addresses
# allowed to sign in, waits for it, runs Playwright (ui/e2e), and stops the stack again.
#
#   scripts/e2e.sh                 all of ui/e2e
#   scripts/e2e.sh -g "two people" extra arguments go to `playwright test`
#
# Needs what AUTH=1 needs (Garage and Mailpit running, the sibling folders: see dev.sh) and
# the browser (ui/README.md). Fresh addresses every run keep the sign-in rate limit (5 codes
# an hour per address) out of the way; the sign-in database is started over for them, so
# this must not run beside a `dev.sh` you are using: it refuses if the proxy port is taken.
set -uo pipefail
cd "$(dirname "$0")/.."

PORT=${PROXY_PORT:-8088}
if (exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null; then
	echo "e2e: something already listens on port $PORT (a dev.sh?). Stop it first: this starts its own stack." >&2
	exit 2
fi

tag=$(head -c 4 /dev/urandom | od -An -tx1 | tr -d ' \n')
export E2E_ALICE="alice-$tag@example.org" E2E_BOB="bob-$tag@example.org"
state=$(mktemp -d); pidfile=$state/pid; log=$state/dev.log

cleanup() {
	if [[ -s $pidfile ]]; then
		kill -TERM "$(cat "$pidfile")" 2>/dev/null
		for _ in $(seq 1 50); do kill -0 "$(cat "$pidfile")" 2>/dev/null || break; sleep 0.1; done
	fi
	[[ ${KEEP_LOG:-} == 1 ]] && echo "e2e: stack log kept at $log" || rm -rf "$state"
}
trap cleanup EXIT

# setsid: its own process group, so stopping it stops everything it started.
AUTH=1 DEV_EMAIL=$E2E_ALICE DEV_EMAIL_EXTRA=$E2E_BOB setsid ./dev.sh > "$log" 2>&1 &
echo $! > "$pidfile"

# The page through the proxy has to be vite's, not only the API answering.
for _ in $(seq 1 150); do
	if curl -s -m 2 -o /dev/null -w '%{http_code}' "http://localhost:$PORT/api/health" | grep -q 200 \
	   && curl -s -m 2 "http://localhost:$PORT/" | grep -qi '<html'; then ready=1; break; fi
	kill -0 "$(cat "$pidfile")" 2>/dev/null || break
	sleep 0.2
done
if [[ -z ${ready:-} ]]; then
	echo "e2e: the stack did not come up. Its output:" >&2; tail -30 "$log" >&2; KEEP_LOG=1; exit 3
fi

cd ui && PROXY_URL=http://localhost:$PORT npx playwright test "$@"
rc=$?
(( rc != 0 )) && KEEP_LOG=1
exit $rc
