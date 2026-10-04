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
#   AUTH=1 ./dev.sh               the whole CLOUD shape on this machine: sign-in by e-mail
#                                  (tiny-auth-ws, mail caught by Mailpit), Caddy in front
#                                  (tiny-proxy-ws), the orchestrator verifying the signed
#                                  identity over a bucket in a local Garage. Open
#                                  http://localhost:$PROXY_PORT, not vite's port. Needs
#                                  Garage and Mailpit running (see docs/design/00-plan.md,
#                                  L1) and the three sibling folders below. Not with GUARD=1.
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

# AUTH=1: where the pieces are. Every one can be moved by its variable.
AUTH_DIR=${TINY_AUTH_DIR:-$HOME/tiny-auth-ws}       # a built tiny-auth-ws, or Go to build one
PROXY_DIR=${PROXY_DIR:-$HOME/tiny-proxy-ws}         # Caddyfile.local and its snippets
GARAGE_DIR=${GARAGE_DIR:-$HOME/garage}              # xkl-local.env, written by its setup.sh
AUTH_STATE=${AUTH_STATE:-$WORKSHOP/.dev-auth}       # keys, database, catalog: throw-away, git-ignored
AUTH_PORT=${AUTH_PORT:-8081}
PROXY_PORT=${PROXY_PORT:-8088}
S3_ENDPOINT=${S3_ENDPOINT:-http://127.0.0.1:3900}
SMTP_ADDR=${SMTP_ADDR:-127.0.0.1:1025}
MAILPIT_URL=${MAILPIT_URL:-http://127.0.0.1:8025}
DEV_EMAIL=${DEV_EMAIL:-dev@example.org}             # the address allowed to sign in
DEV_EMAIL_EXTRA=${DEV_EMAIL_EXTRA:-}                # more of them, comma separated (a second person to test with)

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

c_ws=$'\033[36m'; c_api=$'\033[35m'; c_ui=$'\033[32m'; c_auth=$'\033[34m'; c_proxy=$'\033[37m'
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

if [[ ${AUTH:-} == 1 ]]; then
	[[ ${GUARD:-} == 1 ]] && die "AUTH=1 and GUARD=1 are two different modes: the guard is the desktop's, this is the cloud's"
	command -v caddy >/dev/null || die "caddy is not on the PATH (see tiny-proxy-ws)"
	[[ -f $PROXY_DIR/Caddyfile.local ]] || die "$PROXY_DIR/Caddyfile.local is missing: clone tiny-proxy-ws there, or set PROXY_DIR"
	[[ -r $GARAGE_DIR/xkl-local.env ]] || die "$GARAGE_DIR/xkl-local.env is missing: run $GARAGE_DIR/setup.sh"
	# tcp URL-OR-HOST:PORT: is something listening? A scheme, a path, user info and a
	# bracketed IPv6 host are all taken apart first; without a port, http is 80 and https 443.
	tcp() {
		local u=$1 port=80 host
		[[ $u == https://* ]] && port=443
		u=${u#*://}; u=${u%%/*}; u=${u##*@}
		if [[ $u == \[*\]* ]]; then host=${u%%]*}; host=${host#[}; [[ $u == *\]:* ]] && port=${u##*]:}
		elif [[ $u == *:* ]]; then host=${u%:*}; port=${u##*:}
		else host=$u; fi
		(exec 3<>"/dev/tcp/$host/$port") 2>/dev/null
	}
	tcp "$S3_ENDPOINT" || die "nothing is listening at $S3_ENDPOINT: start Garage (docker compose up -d in $GARAGE_DIR)"
	tcp "$SMTP_ADDR" || die "nothing is listening at $SMTP_ADDR: start Mailpit (docker compose up -d in ~/mailpit)"
	if [[ -x $AUTH_DIR/tiny-auth-ws ]]; then AUTH_BIN=$AUTH_DIR/tiny-auth-ws
	else die "$AUTH_DIR/tiny-auth-ws is not built - run go build -o tiny-auth-ws ./cmd/tiny-auth-ws in $AUTH_DIR"; fi
	check_port "$AUTH_PORT" tiny-auth-ws AUTH
	check_port "$PROXY_PORT" caddy PROXY
fi

[[ -x $WS_DIR/build/xkl-ws ]] \
	|| die "$WS_DIR/build/xkl-ws is not built - run cmake --build build in $WS_DIR"
[[ -x $WORKSHOP/api/xkl-workshop ]] \
	|| die "api/xkl-workshop is not built - run go build -o xkl-workshop . in $WORKSHOP/api"

check_port "$WS_PORT" xkl-ws WS
check_port "$API_PORT" orchestrator API
(( want_ui )) && check_port "$UI_PORT" vite UI

# AUTH=1: state for this run's services. Keys and databases are made once and kept in
# AUTH_STATE, so a restart keeps the same people signed in. Nothing here is a secret that
# matters: the keys are for this machine's test users and never leave it.
if [[ ${AUTH:-} == 1 ]]; then
	umask 077
	mkdir -p "$AUTH_STATE"
	export TINY_AUTH_DB=$AUTH_STATE/auth.db TINY_AUTH_KEYS_DIR=$AUTH_STATE/keys
	[[ -f $TINY_AUTH_KEYS_DIR/jwks.json ]] || "$AUTH_BIN" keys new -dir "$TINY_AUTH_KEYS_DIR" >/dev/null \
		|| die "could not make signing keys in $TINY_AUTH_KEYS_DIR"
	# The allow-list lives in the database, which outlives a run. When DEV_EMAIL is not the
	# address the database was made for (or nothing says which), start the sign-in database
	# over: keys stay, test users and their sessions go. Otherwise an old address could still
	# sign in. An address added by hand with `allow add` stays until then.
	if [[ -e $TINY_AUTH_DB && $(cat "$AUTH_STATE/dev-email" 2>/dev/null) != "$DEV_EMAIL" ]]; then
		printf '%sdev: new sign-in database for %s (the old one was made for another address, or an unknown one)%s\n' "$c_warn" "$DEV_EMAIL" "$c_off"
		rm -f "$TINY_AUTH_DB"
	fi
	printf '%s\n' "$DEV_EMAIL" > "$AUTH_STATE/dev-email"
	"$AUTH_BIN" allow add "$DEV_EMAIL" >/dev/null || die "could not allow $DEV_EMAIL (is another tiny-auth-ws using $TINY_AUTH_DB?)"
	IFS=, read -ra extra_emails <<< "$DEV_EMAIL_EXTRA"
	for e in "${extra_emails[@]}"; do
		[[ -n $e ]] && { "$AUTH_BIN" allow add "$e" >/dev/null || die "could not allow $e"; }
	done

	API_CONFIG=$AUTH_STATE/orchestrator.yaml
	cat > "$API_CONFIG" <<EOF
# Made by dev.sh AUTH=1 on every start. Edit dev.sh, not this.
listen: "127.0.0.1:$API_PORT"
corpus: "$WORKSHOP/corpus"
services:
  - name: xkl-ws
    base_url: "http://127.0.0.1:$WS_PORT"
    health: "/health"
capabilities_refresh: 5s
service_timeout: 30s
log:
  level: info
  slow: 500ms
  large_bytes: 1048576
objects:
  catalog: "$AUTH_STATE/catalog.db"
  s3:
    endpoint: "$S3_ENDPOINT"
    region: eu-west
    bucket: xkl
auth:
  issuer: tiny-auth-ws
  keys_file: "$TINY_AUTH_KEYS_DIR/jwks.json"
  reload: 5s
EOF
	set -a; . "$GARAGE_DIR/xkl-local.env"; set +a   # XKL_S3_ACCESS_KEY, XKL_S3_SECRET_KEY
fi
API_CONFIG=${API_CONFIG:-config.yaml}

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
wait_for "http://127.0.0.1:$WS_PORT/health" xkl-ws

start api "$c_api" "$WORKSHOP/api" "$API_LOG_LEVEL" ./xkl-workshop -config "$API_CONFIG"
wait_for "http://localhost:$API_PORT/api/health" orchestrator

if [[ ${AUTH:-} == 1 ]]; then
	# The sign-in service behind the proxy: it believes X-Forwarded-For only from this
	# machine's proxy, mails by Mailpit, and is reached at the proxy's address.
	TINY_AUTH_LISTEN=127.0.0.1:$AUTH_PORT \
	TINY_AUTH_PUBLIC_URL=http://localhost:$PROXY_PORT \
	TINY_AUTH_SMTP_ADDR=$SMTP_ADDR TINY_AUTH_SMTP_INSECURE=1 TINY_AUTH_SMTP_FROM=login@xkl.localhost \
	TINY_AUTH_TRUSTED_PROXIES=127.0.0.1/32,::1/128 \
		start auth "$c_auth" "$AUTH_DIR" "$API_LOG_LEVEL" "$AUTH_BIN" serve
	wait_for "http://127.0.0.1:$AUTH_PORT/healthz" tiny-auth-ws
fi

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

if [[ ${AUTH:-} == 1 ]]; then
	XKL_PROXY_PORT=$PROXY_PORT XKL_AUTH_UPSTREAM=127.0.0.1:$AUTH_PORT XKL_API_UPSTREAM=127.0.0.1:$API_PORT \
	XKL_UI_UPSTREAM=127.0.0.1:$UI_PORT \
		start proxy "$c_proxy" "$PROXY_DIR" "$API_LOG_LEVEL" caddy run --config Caddyfile.local --adapter caddyfile
	wait_for "http://127.0.0.1:$PROXY_PORT/api/health" caddy \
		&& printf '%sdev: CLOUD SHAPE. open http://localhost:%s/  (not vite'"'"'s port)\n     sign in as %s; the code arrives in %s%s\n' \
			"$c_ui" "$PROXY_PORT" "$DEV_EMAIL" "$MAILPIT_URL" "$c_off"
fi

# If any one of them exits, take the others down rather than leaving a
# half-running stack that looks fine until a request fails.
wait -n
printf '%sdev: a service exited%s\n' "$c_warn" "$c_off"
