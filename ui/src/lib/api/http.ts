import { expired } from '$lib/auth/session.svelte';

/**
 * `fetch` for this app's own API. The same call, except that a 401 tells the session the
 * sign-in has ended (it lasts 30 days, and can be revoked), so the page shows the login card
 * instead of an error. The response is returned as it came: callers keep their own handling.
 */
export async function apiFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
	const res = await fetch(input, init);
	if (res.status === 401) expired();
	return res;
}
