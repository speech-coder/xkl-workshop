import { describe, expect, it } from 'vitest';
import { saveFile, SaveFailed } from './save';

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

describe('saveFile', () => {
	it('tells the shell which folder the dialog starts in', async () => {
		let url = '';
		await saveFile('a.wav', 'audio/wav', ['x'], { fetch: (async (u: string) => ((url = u), new Response(null, { status: 204 }))) as unknown as typeof fetch }, '/data/my corpus');
		expect(url).toBe('/__shell/save?name=a.wav&dir=%2Fdata%2Fmy%20corpus');
	});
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

	it('takes the parts of a binary file (a take) and sends their bytes, with the type', async () => {
		let sent: Blob | null = null;
		const r = await saveFile('t.wav', 'audio/wav', [Uint8Array.of(82, 73), Int16Array.of(1, -2)], {
			fetch: (async (_u: string, init: RequestInit) => {
				sent = init.body as Blob;
				return json({ saved: '/home/u/t.wav' });
			}) as unknown as typeof fetch,
			download: () => expect.unreachable('the shell took it')
		});
		expect(r).toEqual({ how: 'shell', path: '/home/u/t.wav' });
		expect(sent!.type).toBe('audio/wav');
		expect([...new Uint8Array(await sent!.arrayBuffer())]).toEqual([82, 73, 1, 0, 254, 255]);
	});
	it('downloads the parts as one file where there is no shell', async () => {
		let got: { blob: Blob; name: string } | null = null;
		await saveFile('t.wav', 'audio/wav', [Uint8Array.of(1, 2, 3)], {
			fetch: (async () => new Response('x', { status: 404 })) as unknown as typeof fetch,
			download: (blob, name) => (got = { blob, name })
		});
		expect(got!.name).toBe('t.wav');
		expect(got!.blob.size).toBe(3);
	});
	it("reports the shell's own failure, and does not download instead", async () => {
		const failing = (async () => new Response('the file could not be stored: no space left on device\n', { status: 500, headers: { 'X-XKL-Shell': '1' } })) as unknown as typeof fetch;
		const p = saveFile('t.wav', 'audio/wav', [Uint8Array.of(1)], { fetch: failing, download: () => expect.unreachable('the shell failed, it did not say it was not there') });
		await expect(p).rejects.toBeInstanceOf(SaveFailed);
		await expect(p).rejects.toThrow('no space left on device');
	});
	it('still downloads when a server with no shell answers with an error of its own', async () => {
		let got = false;
		await saveFile('t.csv', 'text/csv', 'x', { fetch: (async () => new Response('boom', { status: 500 })) as unknown as typeof fetch, download: () => (got = true) });
		expect(got).toBe(true);
	});
});
