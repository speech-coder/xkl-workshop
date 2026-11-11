import { describe, expect, it } from 'vitest';
import { saveFile } from './save';

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

describe('saveFile', () => {
	it('offers it to the shell first, with the name and the type, and says where it was saved', async () => {
		let seen: { url: string; type: string | null; body: unknown } | null = null;
		const r = await saveFile('a.csv', 'text/csv;charset=utf-8', 'x', {
			fetch: (async (url: string, init: RequestInit) => {
				seen = { url, type: new Headers(init.headers).get('content-type'), body: init.body };
				return json({ saved: '/home/u/a.csv' });
			}) as unknown as typeof fetch,
			download: () => expect.unreachable('the shell took it')
		});
		expect(r).toEqual({ how: 'shell', path: '/home/u/a.csv' });
		expect(seen!.url).toBe('/__shell/save?name=a.csv');
		expect(seen!.type).toBe('text/csv;charset=utf-8');
		expect((seen!.body as Blob).type).toBe('text/csv;charset=utf-8');
	});
	it('says so when the person cancelled the Save dialog, and downloads nothing', async () => {
		const r = await saveFile('a.csv', 'text/csv', 'x', { fetch: (async () => new Response(null, { status: 204 })) as unknown as typeof fetch, download: () => expect.unreachable('cancelled') });
		expect(r).toEqual({ how: 'cancelled' });
	});
	for (const [what, f] of [
		['no route (404)', async () => new Response('not found', { status: 404 })],
		['a page that answers anything with HTML', async () => new Response('<html></html>', { status: 200, headers: { 'Content-Type': 'text/html' } })],
		['a refused connection', async () => Promise.reject(new TypeError('failed'))],
		['an answer that is not what the shell says', async () => json({ other: 1 })]
	] as const) {
		it(`downloads, with the file's own type, where there is a browser instead of a shell: ${what}`, async () => {
			let got: { blob: Blob; name: string } | null = null;
			const r = await saveFile('b.csv', 'text/csv;charset=utf-8', 'hello', { fetch: f as unknown as typeof fetch, download: (blob, name) => (got = { blob, name }) });
			expect(r).toEqual({ how: 'download', name: 'b.csv' });
			expect(got!.name).toBe('b.csv');
			expect(got!.blob.type).toBe('text/csv;charset=utf-8');
			expect(await got!.blob.text()).toBe('hello');
		});
	}
});
