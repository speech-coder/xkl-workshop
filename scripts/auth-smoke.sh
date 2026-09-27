#!/usr/bin/env bash
#
# A real sign-in through the cloud shape started by `AUTH=1 ./dev.sh`, and what a
# signed-in person can then do. Needs the stack running, and prints one line per step.
#
#   scripts/auth-smoke.sh            exit 0 only if every step held
#
# It reads the code from Mailpit, as a person would, and leaves a throw-away cookie jar
# in a private temp folder that it removes. The object it writes it deletes again.
set -uo pipefail

B=${PROXY_URL:-http://localhost:8088}
MAIL=${MAILPIT_URL:-http://127.0.0.1:8025}
E=${DEV_EMAIL:-dev@example.org}
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
jar=$tmp/jar
fails=0

step() { # step "what" expected_status actual_status [detail]
	if [[ $2 == "$3" ]]; then printf 'ok    %s\n' "$1"
	else printf 'FAIL  %s: got %s, wanted %s %s\n' "$1" "$3" "$2" "${4:-}"; fails=$((fails + 1)); fi
}
status() { curl -s -m 10 -o "$tmp/body" -w '%{http_code}' "$@"; }
json() { python3 -I -c "import sys,json; print(json.load(open(sys.argv[1]))$2)" "$1" 2>/dev/null; }

step "health is public"                         200 "$(status "$B/api/health")"
step "a data route without a session is 401"    401 "$(status "$B/api/store/list")"
step "a forged identity header is not believed" 401 "$(status -H 'X-Tiny-Auth-Token: forged' "$B/api/store/list")"

# The inbox may be shared, so nothing is cleared: mail already there for this address is
# remembered, and the one new message that arrives after the request is ours.
inbox() { curl -s -m 5 -G --data-urlencode "query=to:\"$E\"" "$MAIL/api/v1/search" \
	| python3 -I -c "import sys,json; print(' '.join(sorted(m['ID'] for m in json.load(sys.stdin)['messages'])))"; }
before=$(inbox)
c=$(status -c "$jar" -H 'Content-Type: application/json' -d "{\"email\":\"$E\"}" "$B/auth/challenge")
step "ask for a code"                           200 "$c" "$([[ $c == 429 ]] && echo '(rate limit: 5 codes an hour for one address; stop dev.sh, delete .dev-auth/auth.db, start again)')"

code=""; new=()
for _ in $(seq 1 40); do
	new=(); for i in $(inbox); do [[ " $before " == *" $i "* ]] || new+=("$i"); done
	(( ${#new[@]} > 0 )) && break; sleep 0.25
done
(( ${#new[@]} > 1 )) && echo "note  ${#new[@]} new mails for $E, using none: something else is sending to this address" >&2
id=""; (( ${#new[@]} == 1 )) && id=${new[0]}
[[ -n $id ]] && code=$(curl -s -m 5 "$MAIL/api/v1/message/$id" | python3 -I -c "import sys,json,re; print(re.search(r'\b(\d{6})\b', json.load(sys.stdin)['Text']).group(1))" 2>/dev/null)
step "the code arrived in Mailpit"              yes "$([[ -n $code ]] && echo yes || echo no)"
# Only our own message is removed, so repeated runs do not fill the inbox.
[[ -n $id ]] && curl -s -m 5 -X DELETE -H 'Content-Type: application/json' -d "{\"IDs\":[\"$id\"]}" "$MAIL/api/v1/messages" -o /dev/null

step "a wrong code is refused"                  401 "$(status -b "$jar" -H 'Content-Type: application/json' -d "{\"email\":\"$E\",\"code\":\"000000\"}" "$B/auth/verify")"
step "the right code signs in"                  200 "$(status -b "$jar" -c "$jar" -H 'Content-Type: application/json' -d "{\"email\":\"$E\",\"code\":\"$code\"}" "$B/auth/verify")"
step "a data route now answers"                 200 "$(status -b "$jar" "$B/api/store/list")"

key="corpora/smoke/probe-$$.meta.json"
doc='{"schema":"xkl.recording-meta/1","recording":{"name":"smoke"}}'
step "write an object (through S3 in Garage)"   201 "$(status -b "$jar" -X PUT -H 'If-None-Match: *' -H 'Content-Type: application/json' -d "$doc" "$B/api/store/objects/$key")"
rev=$(json "$tmp/body" "['rev']")
step "read it back"                             200 "$(status -b "$jar" "$B/api/store/objects/$key")"
[[ $(json "$tmp/body" "['recording']['name']") == smoke ]] || { echo "FAIL  the object read back is not what was written"; fails=$((fails + 1)); }
step "delete it"                                200 "$(status -b "$jar" -X DELETE -H "If-Match: \"$rev\"" "$B/api/store/objects/$key")"

step "sign out"                                 204 "$(status -b "$jar" -c "$jar" -X POST "$B/auth/logout")"
step "the session no longer works"              401 "$(status -b "$jar" "$B/api/store/list")"

(( fails == 0 )) && echo "all steps held" || { echo "$fails step(s) failed"; exit 1; }
