import { beforeEach, describe, expect, it } from 'vitest';
import { apiFetch } from '$lib/api/http';
import { classify, expired, probe, session } from './session.svelte';

const reply = (status: number, type: string | null) => async () =>
	new Response(status === 204 ? null : '{}', { status, headers: type ? { 'Content-Type': type } : {} });

beforeEach(() => {
	session.mode = 'unknown';
});

describe('classify', () => {
	it.each([
		[200, 'application/json', 'signed_in'],
		[200, 'application/json; charset=utf-8', 'signed_in'],
		[401, 'application/json', 'signed_out'],
		// The dev server answers any unknown path with the app's own HTML, status 200: that is
		// "no sign-in here", not "signed in".
		[200, 'text/html', 'local'],
		[200, null, 'local'],
		[404, 'application/json', 'local'],
		[404, 'text/html', 'local'],
		[401, 'text/html', 'local'], // a 401 that is not the sign-in service's
		[500, 'application/json', 'local']
	] as const)('%i %s is %s', (status, type, want) => {
		expect(classify(status, type)).toBe(want);
	});
});

describe('probe', () => {
	it('asks the sign-in service on this origin, with its cookie', async () => {
		let seen: [unknown, RequestInit | undefined] | null = null;
		await probe((async (u: unknown, i?: RequestInit) => {
			seen = [u, i];
			return new Response('[]', { status: 200, headers: { 'Content-Type': 'application/json' } });
		}) as typeof fetch);
		expect(seen).toEqual(['/auth/devices', { credentials: 'same-origin', signal: expect.any(AbortSignal) }]);
		expect(session.mode).toBe('signed_in');
	});

	it('says signed out for a 401 from the service, and local for no service or no answer', async () => {
		await probe(reply(401, 'application/json') as unknown as typeof fetch);
		expect(session.mode).toBe('signed_out');
		await probe(reply(200, 'text/html') as unknown as typeof fetch);
		expect(session.mode).toBe('local');
		await probe((async () => {
			throw new TypeError('network down');
		}) as unknown as typeof fetch);
		expect(session.mode).toBe('local');
	});
});

describe('a service that accepts the connection and never answers', () => {
	it('is taken as no sign-in to ask for, once the time is up, and the request is aborted', async () => {
		let aborted = false;
		const hang = ((_u: unknown, i?: RequestInit) =>
			new Promise((_res, rej) => i?.signal?.addEventListener('abort', () => { aborted = true; rej(new DOMException('aborted', 'AbortError')); }))) as unknown as typeof fetch;
		await probe(hang, 20);
		expect(session.mode).toBe('local');
		expect(aborted).toBe(true);
	});

	it('does not cut off one that answers in time', async () => {
		await probe(reply(401, 'application/json') as unknown as typeof fetch, 1000);
		expect(session.mode).toBe('signed_out');
	});
});

describe('a 401 from the API', () => {
	const withFetch = async (status: number) => {
		const saved = globalThis.fetch;
		globalThis.fetch = reply(status, 'application/json') as unknown as typeof fetch;
		try {
			return await apiFetch('/api/corpus');
		} finally {
			globalThis.fetch = saved;
		}
	};

	it('ends a signed-in session, and hands the response back unchanged', async () => {
		session.mode = 'signed_in';
		const res = await withFetch(401);
		expect(res.status).toBe(401);
		expect(session.mode).toBe('signed_out');
	});

	it('changes nothing for the desktop, whose 401 is the guard and not a sign-in', async () => {
		session.mode = 'local';
		await withFetch(401);
		expect(session.mode).toBe('local');
	});

	it('changes nothing for any other status', async () => {
		session.mode = 'signed_in';
		for (const s of [200, 403, 404, 500]) await withFetch(s);
		expect(session.mode).toBe('signed_in');
	});

	it('expired() on a page that is not signed in does nothing', () => {
		session.mode = 'signed_out';
		expired();
		expect(session.mode).toBe('signed_out');
	});
});
