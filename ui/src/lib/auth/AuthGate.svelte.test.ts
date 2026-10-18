// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { createRawSnippet } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AuthClient } from 'tiny-auth-ui';
import AuthGate from './AuthGate.svelte';
import { session, expired } from './session.svelte';
import { spectralSlice } from '$lib/api/client';

let mounted: ReturnType<typeof mount>[] = [];
const realFetch = globalThis.fetch;

/** The app, as far as the gate is concerned: something that says how many times it was built. */
let built = 0;
const app = createRawSnippet(() => ({
	render: () => `<div id="app">app #${++built}</div>`
}));

function stubProbe(status: number, type: string) {
	globalThis.fetch = (async () =>
		new Response('{}', { status, headers: { 'Content-Type': type } })) as unknown as typeof fetch;
}

function fakeClient(over: Partial<AuthClient> = {}): AuthClient {
	return {
		challenge: async () => ({ kind: 'ok' }),
		verify: async () => ({ kind: 'signed_in', newUser: false, expires: '' }),
		pendingConsent: async () => ({ kind: 'invalid' }),
		accept: async () => ({ kind: 'invalid' }),
		decline: async () => ({ kind: 'ok' }),
		logout: async () => ({ kind: 'ok' }),
		...over
	};
}

async function show(client: AuthClient) {
	const target = document.body.appendChild(document.createElement('div'));
	mounted.push(mount(AuthGate, { target, props: { children: app, client } }));
	// onMount starts the probe; let its fetch and the state change land.
	for (let i = 0; i < 5; i++) await Promise.resolve();
	await new Promise((r) => setTimeout(r, 0));
	flushSync();
}
const q = (sel: string) => document.querySelector(sel);
const settle = async () => {
	await new Promise((r) => setTimeout(r, 0));
	flushSync();
};

async function signInThroughTheCard() {
	const email = q('input[type=email]') as HTMLInputElement;
	email.value = 'a@b.org';
	email.dispatchEvent(new Event('input', { bubbles: true }));
	q('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
	await settle();
	const code = q('input[name=code]') as HTMLInputElement;
	code.value = '123456';
	code.dispatchEvent(new Event('input', { bubbles: true }));
	q('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
	await settle();
}

beforeEach(() => {
	session.mode = 'unknown';
	built = 0;
});
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
	globalThis.fetch = realFetch;
});

describe('AuthGate', () => {
	it('shows the app and no sign-out where there is no sign-in (the desktop)', async () => {
		stubProbe(200, 'text/html');
		await show(fakeClient());
		expect(q('#app')).not.toBeNull();
		expect(q('.signout')).toBeNull();
		expect(q('.tiny-auth')).toBeNull();
	});

	it('shows the login card, and not the app, to someone who is signed out', async () => {
		stubProbe(401, 'application/json');
		await show(fakeClient());
		expect(q('#app')).toBeNull();
		expect(q('.tiny-auth h2')?.textContent).toBe('Sign in');
		expect(q('.brand')?.textContent).toBe('mxklab');
		expect(built).toBe(0); // the app was never built, so it never asked for data
	});

	it('shows the app and a sign-out to someone who is signed in', async () => {
		stubProbe(200, 'application/json');
		await show(fakeClient());
		expect(q('#app')).not.toBeNull();
		expect(q('.signout')).not.toBeNull();
		expect(q('.tiny-auth')).toBeNull();
	});

	it('says nothing is wrong while it is still finding out', () => {
		globalThis.fetch = (() => new Promise(() => {})) as unknown as typeof fetch;
		const target = document.body.appendChild(document.createElement('div'));
		mounted.push(mount(AuthGate, { target, props: { children: app, client: fakeClient() } }));
		flushSync();
		expect(q('#app')).toBeNull();
		expect(q('.tiny-auth')).toBeNull();
		expect(q('[role=status]')?.textContent).toBe('Loading…');
	});

	it('signs out: asks the service, shows the card, and drops the app', async () => {
		stubProbe(200, 'application/json');
		const logout = vi.fn(async () => ({ kind: 'ok' }) as const);
		await show(fakeClient({ logout }));
		(q('.signout') as HTMLButtonElement).click();
		await settle();
		expect(logout).toHaveBeenCalledTimes(1);
		expect(q('#app')).toBeNull();
		expect(q('.tiny-auth h2')?.textContent).toBe('Sign in');
		expect(session.mode).toBe('signed_out');
	});

	it.each([
		['the service is unreachable', { kind: 'network' }],
		['the service fails', { kind: 'error', status: 500 }]
	] as const)('stays signed in, and says so, when sign-out did not happen (%s)', async (_n, outcome) => {
		stubProbe(200, 'application/json');
		await show(fakeClient({ logout: async () => outcome }));
		(q('.signout') as HTMLButtonElement).click();
		await settle();
		expect(q('#app')).not.toBeNull();
		expect(q('.tiny-auth')).toBeNull();
		expect(session.mode).toBe('signed_in');
		expect(q('[role=alert]')?.textContent).toContain('Could not sign out');
	});

	it.each([
		['signs out', () => { (q('.signout') as HTMLButtonElement).click(); }],
		['has the session expire', () => { expired(); }]
	] as const)('forgets the slices it had when someone %s, so the next person is not shown them', async (_n, leave) => {
		let slices = 0;
		globalThis.fetch = (async (url: string) => {
			if (String(url).startsWith('/api/spectral-slice')) {
				slices++;
				return new Response(JSON.stringify({ peaks: [], spectrum: [], f0_hz: 0, rms_db: 0, _manifest: {} }), { status: 200, headers: { 'Content-Type': 'application/json' } });
			}
			return new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } });
		}) as unknown as typeof fetch;
		await show(fakeClient());
		await spectralSlice('shared/name', 10);
		await spectralSlice('shared/name', 10);
		expect(slices).toBe(1);
		leave();
		await settle();
		expect(session.mode).toBe('signed_out');
		await spectralSlice('shared/name', 10);
		expect(slices).toBe(2);
	});

	it('treats a 401 on sign-out as already signed out', async () => {
		stubProbe(200, 'application/json');
		await show(fakeClient({ logout: async () => ({ kind: 'invalid' }) }));
		(q('.signout') as HTMLButtonElement).click();
		await settle();
		expect(session.mode).toBe('signed_out');
	});

	it('builds the app afresh after signing in, so it loads as the new person', async () => {
		stubProbe(401, 'application/json');
		await show(fakeClient());
		await signInThroughTheCard();
		expect(q('.tiny-auth')).toBeNull();
		expect(q('#app')?.textContent).toBe('app #1');
		expect(session.mode).toBe('signed_in');
		expect(q('.signout')).not.toBeNull();
	});

	it('goes back to the card when a call finds the session has ended, and builds the app again on the way back in', async () => {
		stubProbe(200, 'application/json');
		await show(fakeClient());
		expect(q('#app')?.textContent).toBe('app #1');
		const { apiFetch } = await import('$lib/api/http');
		globalThis.fetch = (async () => new Response('{}', { status: 401 })) as unknown as typeof fetch;
		await apiFetch('/api/corpus');
		await settle();
		expect(q('#app')).toBeNull();
		expect(q('.tiny-auth h2')?.textContent).toBe('Sign in');
		await signInThroughTheCard();
		expect(q('#app')?.textContent).toBe('app #2'); // a new build, not the old one kept
	});
});
