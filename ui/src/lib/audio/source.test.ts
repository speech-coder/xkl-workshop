import { describe, expect, it, vi } from 'vitest';
import { createBlobSource, needsBlobSource } from './source';

describe('needsBlobSource', () => {
	it.each([
		['http:', false],
		['https:', false],
		['wails:', true],
		['file:', true],
		['app:', true]
	])('%s -> %s', (protocol, want) => {
		expect(needsBlobSource({ protocol })).toBe(want);
	});
	it('is false where there is no page to ask', () => {
		expect(needsBlobSource(undefined)).toBe(false);
	});
});

function rig(over: { status?: number; fail?: boolean } = {}) {
	const made: string[] = [];
	const revoked: string[] = [];
	const asked: string[] = [];
	const fetch = vi.fn(async (u: RequestInfo | URL) => {
		asked.push(String(u));
		if (over.fail) throw new TypeError('network');
		return new Response(new Uint8Array([1, 2, 3]), { status: over.status ?? 200 });
	}) as unknown as typeof globalThis.fetch;
	const source = createBlobSource({
		fetch,
		createObjectURL: () => { const u = `blob:${made.length}`; made.push(u); return u; },
		revokeObjectURL: (u) => { revoked.push(u); }
	});
	return { source, made, revoked, asked };
}

describe('createBlobSource', () => {
	it('fetches the bytes once and hands back an object URL, however often it is asked', async () => {
		const { source, asked, made } = rig();
		const [a, b] = await Promise.all([source.load('/api/audio/x'), source.load('/api/audio/x')]);
		expect(await source.load('/api/audio/x')).toBe(a);
		expect(b).toBe(a);
		expect(asked).toEqual(['/api/audio/x']);
		expect(made).toHaveLength(1);
	});

	it('frees the old bytes when another recording is asked for', async () => {
		const { source, revoked } = rig();
		const first = await source.load('/api/audio/a');
		const second = await source.load('/api/audio/b');
		expect(second).not.toBe(first);
		await Promise.resolve();
		expect(revoked).toEqual([first]);
	});

	it('release frees what is held, once, and a later load fetches again', async () => {
		const { source, revoked, asked } = rig();
		await source.load('/api/audio/a');
		source.release();
		source.release();
		await Promise.resolve();
		expect(revoked).toHaveLength(1);
		await source.load('/api/audio/a');
		expect(asked).toHaveLength(2);
	});

	it('frees a load that was still in flight when it was released', async () => {
		const { source, revoked, made } = rig();
		const pending = source.load('/api/audio/a');
		source.release();
		await pending;
		await Promise.resolve();
		expect(revoked).toEqual(made);
	});

	it.each([[{ status: 404 }], [{ status: 500 }], [{ fail: true }]])('says why it failed (%j), and does not remember the failure', async (over) => {
		const { source, asked } = rig(over);
		await expect(source.load('/api/audio/a')).rejects.toThrow();
		await expect(source.load('/api/audio/a')).rejects.toThrow();
		expect(asked).toHaveLength(2);
	});
});
