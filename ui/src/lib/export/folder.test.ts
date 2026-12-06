import { describe, expect, it } from 'vitest';
import { pickFolder } from './folder';

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

describe('pickFolder', () => {
	it('asks the shell, and answers the folder the person chose', async () => {
		let seen: { url: string; method?: string } | null = null;
		const r = await pickFolder((async (url: string, init: RequestInit) => {
			seen = { url, method: init.method };
			return json({ folder: '/home/u/rec' });
		}) as unknown as typeof fetch);
		expect(r).toEqual({ how: 'shell', path: '/home/u/rec' });
		expect(seen).toEqual({ url: '/__shell/folder', method: 'POST' });
	});
	it('says so when the dialog was cancelled', async () => {
		expect(await pickFolder((async () => new Response(null, { status: 204 })) as unknown as typeof fetch)).toEqual({ how: 'cancelled' });
	});
	for (const [what, f] of [
		['no route (404)', async () => new Response('not found', { status: 404 })],
		['HTML for anything', async () => new Response('<html></html>', { headers: { 'Content-Type': 'text/html' } })],
		['a refused connection', async () => Promise.reject(new TypeError('failed'))],
		['an answer that is not the shell\'s', async () => json({ other: 1 })]
	] as const) {
		it(`says there is no shell in a browser: ${what}`, async () => {
			expect(await pickFolder(f as unknown as typeof fetch)).toEqual({ how: 'none' });
		});
	}
	it('reports a dialog that failed, as the shell says it', async () => {
		expect(await pickFolder((async () => new Response('the folder dialog failed: x', { status: 500 })) as unknown as typeof fetch)).toEqual({
			how: 'failed',
			message: 'the folder dialog failed: x'
		});
	});
});
