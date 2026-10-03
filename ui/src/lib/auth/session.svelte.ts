/**
 * Whether this page has a signed-in person, and what to do when the answer changes.
 *
 * Two deployments serve this one app (design 02). On the desktop there is no sign-in at all.
 * In the cloud the proxy puts `tiny-auth-ws` at `/auth/*` on this same origin and keeps every
 * `/api` call behind a session. The app learns which it is in by asking `/auth/devices`, a
 * route that exists only there: a JSON 200 means signed in, a JSON 401 means signed out, and
 * anything else (no such route, or the dev server's HTML fallback for it) means there is no
 * sign-in to ask for.
 */
export type Mode = 'unknown' | 'local' | 'signed_out' | 'signed_in';

export const session: { mode: Mode } = $state({ mode: 'unknown' });

/** What the answer of `GET /auth/devices` says about this page. Only JSON counts. */
export function classify(status: number, contentType: string | null): Mode {
	const json = (contentType ?? '').toLowerCase().includes('application/json');
	if (json && status === 200) return 'signed_in';
	if (json && status === 401) return 'signed_out';
	return 'local';
}

/** How long to wait for `/auth/devices` before taking it that there is no sign-in to ask for. */
export const PROBE_TIMEOUT_MS = 5000;

export async function probe(f: typeof fetch = (...a) => fetch(...a), timeoutMs = PROBE_TIMEOUT_MS): Promise<void> {
	const ctl = new AbortController();
	const timer = setTimeout(() => ctl.abort(), timeoutMs);
	try {
		const res = await f('/auth/devices', { credentials: 'same-origin', signal: ctl.signal });
		session.mode = classify(res.status, res.headers.get('content-type'));
	} catch {
		session.mode = 'local'; // nothing answered, or not in time: whatever else fails will say so itself
	} finally {
		clearTimeout(timer);
	}
}

/** An API call came back 401. Only a signed-in page has anything to lose by it. */
export function expired(): void {
	if (session.mode === 'signed_in') session.mode = 'signed_out';
}

export function signedIn(): void {
	session.mode = 'signed_in';
}

export function signedOut(): void {
	session.mode = 'signed_out';
}
