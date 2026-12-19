#!/usr/bin/env bash
#
# Restarts WSLg's sound server when it has hung (docs/troubleshooting-linux.md, "No sound under WSL"). WSLg carries Linux sound
# to Windows through its Remote Desktop client; when that client stops reading, WSLg's PulseAudio blocks writing to it (its
# rdp-sink thread waits in sock_alloc_send_pskb), its main thread waits on the lock that thread holds, and every Linux app goes
# silent. The process ignores a plain kill while it is stuck, so it is killed outright; WSLGd starts a new one at once.
#
#   ./wslg-audio-reset.sh           # say what state it is in, and restart it only if it is stuck
#   ./wslg-audio-reset.sh --force   # restart it whatever state it is in
#
# Runs from inside WSL: it reaches WSLg's own system distribution through wsl.exe --system. Restarting the sound server does not
# touch the WSL session, its windows or anything else running; an app that was playing may need Play pressed again.
set -uo pipefail

force=0
case ${1:-} in
	'') ;;
	--force) force=1 ;;
	-h|--help) sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
	*) echo "unknown option: $1 (--force or --help)" >&2; exit 2 ;;
esac

if [[ -z ${WSL_DISTRO_NAME:-} || ! -S /mnt/wslg/PulseServer ]]; then
	echo "This is not WSL with WSLg (no WSL_DISTRO_NAME, or no /mnt/wslg/PulseServer): nothing to reset here." >&2
	exit 1
fi
command -v wsl.exe >/dev/null || { echo "wsl.exe is not reachable from here (Windows interop off?)" >&2; exit 1; }
# Without it the socket check would fail every time and look like a hung server.
command -v python3 >/dev/null || { echo "python3 is needed to check the sound server (sudo apt install python3)" >&2; exit 1; }

# wsl.exe warns when it cannot translate the current folder into a Windows path; run it from one it can.
sys() { (cd /mnt/c 2>/dev/null || cd /; wsl.exe --system "$@" | tr -d '\r'); }
# The first, should there ever be two (one starting as the other ends).
server_pid() { sys -e pidof pulseaudio | awk '{print $1}'; }
# One line per thread: its name and what it waits in.
threads() { sys -u root -e sh -c 'for t in /proc/'"$1"'/task/*; do printf "%s %s\n" "$(cat "$t/comm")" "$(cat "$t/wchan")"; done'; }
# Whether a client gets an answer from the socket: 0 it answered, 3 it did not (a hung server refuses the connection, or takes it
# and never answers), anything else the check itself could not be made (a permission, a Python that fails: 1 is Python's own
# status for an uncaught error), which is no reason either way.
probe() {
	python3 -I - <<'EOF'
import socket, struct, sys
s = socket.socket(socket.AF_UNIX)
s.settimeout(3)
try:
  try:
    s.connect('/mnt/wslg/PulseServer')
    # The native protocol's AUTH command (command 8, tag 0, version 35, a 256-byte cookie): a working server answers it.
    payload = b'L' + struct.pack('!I', 8) + b'L' + struct.pack('!I', 0) + b'L' + struct.pack('!I', 35) + b'x' + struct.pack('!I', 256) + bytes(256)
    s.sendall(struct.pack('!IIIII', len(payload), 0xffffffff, 0, 0, 0) + payload)
    if not s.recv(20):
        sys.exit(3)  # it closed without a word
  except (socket.timeout, BlockingIOError, ConnectionRefusedError, FileNotFoundError):
    sys.exit(3)
  except (ConnectionResetError, BrokenPipeError):
    sys.exit(0)  # it read the request and hung up on it: something is listening and acting
except SystemExit:
    raise
except Exception as e:
    print(f"The sound server could not be checked: {e}", file=sys.stderr)
    sys.exit(2)
sys.exit(0)
EOF
}
answers() { probe; }
blocked_writing() { grep -q '^rdp-sink sock_alloc_send_pskb' <<<"$1"; }

pid=$(server_pid)
if [[ -z $pid ]]; then
	echo "WSLg's PulseAudio is not running. WSLGd normally restarts it; if sound stays off, run wsl --shutdown in Windows." >&2
	exit 1
fi
state=$(threads "$pid")
echo "WSLg's PulseAudio is pid $pid. Its threads wait in:"
sed 's/^/  /' <<<"$state"

# Restarted only for what lasts: a socket that does not answer, or rdp-sink still blocked writing 5 s after it was first seen so (it
# has also cleared by itself). A check that could not be made restarts nothing.
stuck=0
probe; answered=$?
if [[ $answered != 0 && $answered != 3 ]]; then
	echo "Nothing was restarted, since its state is not known. --force restarts it anyway." >&2
	[[ $force == 1 ]] || exit 1
elif [[ $answered == 3 ]]; then
	echo "Its socket does not answer a client."
	stuck=1
elif blocked_writing "$state"; then
	echo "The rdp-sink thread is blocked writing to Windows. Looking again in 5 s..."
	sleep 5
	if blocked_writing "$(threads "$pid")"; then
		echo "Still blocked: the sound has stopped going out."
		stuck=1
	else
		echo "It went on by itself."
	fi
fi

if [[ $stuck == 0 && $force == 0 ]]; then
	echo "It is working, so it was left alone: press Play again. If nothing plays, --force restarts it anyway."
	exit 0
fi

echo "Restarting it..."
sys -u root -e kill -9 "$pid"
for _ in $(seq 1 30); do
	sleep 0.5
	new=$(server_pid)
	[[ -n $new && $new != "$pid" ]] && break
done
if [[ -z ${new:-} || $new == "$pid" ]]; then
	echo "No new PulseAudio started within 15 s. Run wsl --shutdown in Windows (it closes every WSL app)." >&2
	exit 1
fi
for _ in $(seq 1 20); do answers && break; sleep 0.5; done
if answers; then
	echo "A new PulseAudio (pid $new) is running and answers. Press Play again in the app."
else
	echo "A new PulseAudio (pid $new) started but does not answer yet. Try again in a moment, or run wsl --shutdown in Windows." >&2
	exit 1
fi
