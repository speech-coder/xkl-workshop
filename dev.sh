#!/usr/bin/env bash
#
# Start the three services in one terminal, with interleaved prefixed output
# and a clean log per service.
#
#   ./dev.sh              start everything
#   ./dev.sh --no-ui      just the two back ends
#   tail -f logs/ws.log   one service on its own, unprefixed
#
# Ctrl-C stops all three.
#
# Log levels are per service, and they filter REQUESTS, not startup - every
# service prints what it is and how it is configured whatever the level:
#
#   info    every request
#   warn    only requests that failed, took over 500 ms, or moved over 1 MiB
#   error   only requests that failed
#
#   WS_LOG_LEVEL=info ./dev.sh     turn xkl-ws back up for one run
#   LOG_LEVEL=warn ./dev.sh        quieten everything at once
#
#   GUARD=1 ./dev.sh               run with the desktop guard on (design 02, Q66):
#                                  a random launch token for the orchestrator, added
#                                  to proxied requests by vite, and only the vite
#                                  origin accepted. The way to see what the desktop
#                                  application will see.
#
# xkl-ws defaults to warn here and the other two to info. It is the only one
# being polled: the orchestrator asks it for /capabilities every five seconds
# (capabilities_refresh in api/config.yaml), which at info is twelve lines a
# minute saying nothing, for as long as the stack is up.
#
set -uo pipefail

WORKSHOP=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
WS_DIR=${WS_DIR:-$HOME/xkl-ws}
LOG_DIR=${LOG_DIR:-$WORKSHOP/logs}

WS_PORT=${WS_PORT:-3000}
API_PORT=${API_PORT:-8080}
UI_PORT=${UI_PORT:-5173}

# LOG_LEVEL, when set, is the default for all three; each can still be
# overridden on its own.
LOG_LEVEL=${LOG_LEVEL:-}
WS_LOG_LEVEL=${WS_LOG_LEVEL:-${LOG_LEVEL:-warn}}
API_LOG_LEVEL=${API_LOG_LEVEL:-${LOG_LEVEL:-info}}
UI_LOG_LEVEL=${UI_LOG_LEVEL:-${LOG_LEVEL:-info}}

# The desktop guard, if asked for. The token is made here, for this run, and
# handed to the two processes that need it by environment, so it is written
# nowhere and shown nowhere.
if [[ ${GUARD:-} == 1 ]]; then
	XKL_LAUNCH_TOKEN=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
	XKL_ALLOWED_ORIGINS="http://localhost:$UI_PORT,http://127.0.0.1:$UI_PORT"
	export XKL_LAUNCH_TOKEN XKL_ALLOWED_ORIGINS
fi

pids=()
names=()
want_ui=1
[[ ${1:-} == --no-ui ]] && want_ui=0

c_ws=$'\033[36m'; c_api=$'\033[35m'; c_ui=$'\033[32m'
c_warn=$'\033[33m'; c_err=$'\033[31m'; c_off=$'\033[0m'

die() { printf '%sdev: %s%s\n' "$c_err" "$*" "$c_off" >&2; exit 1; }

# ---------------------------------------------------------------- preflight
#
# A port already held is the usual way this goes wrong, and "address in use"
# from three services at once is hard to read. Say which, and say what holds
# it, before starting anything.
check_port() {
	local port=$1 what=$2
	local holder
	holder=$(ss -ltnp "sport = :$port" 2>/dev/null | awk 'NR>1 {print $NF}' | head -1)
	if [[ -n $holder ]]; then
		printf '%sdev: port %s (%s) is already in use by %s%s\n' \
			"$c_err" "$port" "$what" "${holder:-something}" "$c_off" >&2
		printf '     stop it first, or set %s_PORT to something else\n' "$3" >&2
		exit 1
	fi
}

[[ -x $WS_DIR/build/xkl-ws ]] \
	|| die "$WS_DIR/build/xkl-ws is not built - run cmake --build build in $WS_DIR"
[[ -x $WORKSHOP/api/xkl-workshop ]] \
	|| die "api/xkl-workshop is not built - run go build -o xkl-workshop . in $WORKSHOP/api"

check_port "$WS_PORT" xkl-ws WS
check_port "$API_PORT" orchestrator API
(( want_ui )) && check_port "$UI_PORT" vite UI

# Every log is truncated at the start of a session, so a file never carries two
# runs and never grows without bound across them. The whole directory rather
# than just the files about to be written: a run with --no-ui would otherwise
# leave the previous run's ui.log sitting there looking current, which is worse
# than no log at all.
mkdir -p "$LOG_DIR"
rm -f "$LOG_DIR"/*.log

# ------------------------------------------------------------------- launch
#
# stdbuf -oL matters. Drogon writes its log through stdio, which is BLOCK
# buffered when stdout is a pipe rather than a terminal - so without this the
# service looks silent for pages at a time, and anything still in the buffer is
# lost when it is killed. That is not hypothetical: it is why xkl-ws appeared
# to log nothing at all when its output was first captured to a file.
#
# XKL_LOG_LEVEL is passed in the environment rather than on a command line or in
# a config file, because both back ends read the same variable and neither
# config file should have to change to run one of them quieter for one session.
# The UI is the exception: vite has its own --logLevel flag and no reason to
# learn ours.
start() {
	local name=$1 colour=$2 dir=$3 level=$4; shift 4
	local log="$LOG_DIR/$name.log"
	: > "$log"
	XKL_LOG_LEVEL="$level" \
	bash -c 'cd "$1" || exit 1; shift; exec stdbuf -oL -eL "$@"' _ "$dir" "$@" \
		> >(tee -a "$log" | sed -u "s/^/${colour}[${name}]${c_off} /") 2>&1 &
	pids+=("$!")
	names+=("$name")
}

# The whole tree, because `bun run dev` spawns vite as a child: killing bun
# alone would leave the dev server holding its port.
kill_tree() {
	local pid=$1 sig=${2:-TERM} child
	for child in $(pgrep -P "$pid" 2>/dev/null); do kill_tree "$child" "$sig"; done
	kill "-$sig" "$pid" 2>/dev/null
}

cleanup() {
	trap - INT TERM EXIT
	printf '\n%sdev: stopping%s\n' "$c_warn" "$c_off"
	local pid
	for pid in "${pids[@]}"; do kill_tree "$pid" TERM; done
	for _ in $(seq 1 25); do
		local alive=0
		for pid in "${pids[@]}"; do kill -0 "$pid" 2>/dev/null && alive=1; done
		(( alive )) || break
		sleep 0.2
	done
	for pid in "${pids[@]}"; do kill_tree "$pid" KILL; done
	printf '%sdev: logs in %s%s\n' "$c_warn" "$LOG_DIR" "$c_off"
	# Explicit, so a Ctrl-C does not fall back through to the "a service
	# exited" line below and read as though something crashed.
	exit 0
}
trap cleanup INT TERM EXIT

wait_for() {
	local url=$1 what=$2
	for _ in $(seq 1 100); do
		curl -sf -o /dev/null --max-time 1 "$url" && return 0
		sleep 0.1
	done
	printf '%sdev: %s did not answer %s - carrying on anyway%s\n' \
		"$c_warn" "$what" "$url" "$c_off" >&2
	return 1
}

printf '%sdev: logs -> %s (ws=%s api=%s ui=%s)%s\n' \
	"$c_warn" "$LOG_DIR" "$WS_LOG_LEVEL" "$API_LOG_LEVEL" "$UI_LOG_LEVEL" "$c_off"
[[ ${GUARD:-} == 1 ]] && printf '%sdev: desktop guard ON (launch token in the environment of api and ui only)%s\n' "$c_warn" "$c_off"

# Order matters. The orchestrator discovers analyzers by calling /capabilities
# at startup and then on a timer; starting it before xkl-ws answers means
# "no DSP service is reachable" until the next refresh.
start ws "$c_ws" "$WS_DIR" "$WS_LOG_LEVEL" ./build/xkl-ws
wait_for "http://localhost:$WS_PORT/health" xkl-ws

start api "$c_api" "$WORKSHOP/api" "$API_LOG_LEVEL" ./xkl-workshop -config config.yaml
wait_for "http://localhost:$API_PORT/api/health" orchestrator

if (( want_ui )); then
	# Vite's own flag, and it does NOT share the rule above: at warn it also
	# suppresses its startup banner, which is where the URL normally comes
	# from. Hence the line below - dev.sh prints the URL itself, so "startup
	# survives every level" stays true of this script even where vite drops it.
	start ui "$c_ui" "$WORKSHOP/ui" "$UI_LOG_LEVEL" \
		bun run dev --logLevel "$UI_LOG_LEVEL"
	wait_for "http://localhost:$UI_PORT/" vite \
		&& printf '%sdev: open http://localhost:%s/%s\n' "$c_ui" "$UI_PORT" "$c_off"
fi

# If any one of them exits, take the others down rather than leaving a
# half-running stack that looks fine until a request fails.
wait -n
printf '%sdev: a service exited%s\n' "$c_warn" "$c_off"
