import { describe, expect, it, vi } from 'vitest';
import { Memo } from './memo';

describe('Memo', () => {
	it('asks once for the same key, and gives the same answer', async () => {
		const m = new Memo<number>(4);
		const make = vi.fn(() => Promise.resolve(7));
		expect(await m.get('a', make)).toBe(7);
		expect(await m.get('a', make)).toBe(7);
		expect(make).toHaveBeenCalledTimes(1);
	});

	it('asks again for another key', async () => {
		const m = new Memo<string>(4);
		const make = vi.fn((k: string) => Promise.resolve(k));
		await m.get('a', () => make('a'));
		await m.get('b', () => make('b'));
		expect(make).toHaveBeenCalledTimes(2);
	});

	it('shares one request between askers at the same time', async () => {
		const m = new Memo<number>(4);
		let resolve!: (n: number) => void;
		const make = vi.fn(() => new Promise<number>((r) => (resolve = r)));
		const a = m.get('k', make);
		const b = m.get('k', make);
		resolve(3);
		expect(await a).toBe(3);
		expect(await b).toBe(3);
		expect(make).toHaveBeenCalledTimes(1);
	});

	it('forgets a failure, so the next ask is made afresh', async () => {
		const m = new Memo<number>(4);
		await expect(m.get('k', () => Promise.reject(new Error('refused')))).rejects.toThrow('refused');
		await Promise.resolve(); // the forgetting runs after the rejection settles
		expect(m.size).toBe(0);
		expect(await m.get('k', () => Promise.resolve(1))).toBe(1);
	});

	it('does not drop a newer ask under the same key when an older one fails late', async () => {
		const m = new Memo<number>(4);
		let fail!: (e: Error) => void;
		const first = m.get('k', () => new Promise<number>((_r, rej) => (fail = rej)));
		first.catch(() => {});
		m.clear();
		const second = m.get('k', () => Promise.resolve(9));
		fail(new Error('late'));
		await Promise.resolve();
		await Promise.resolve();
		expect(m.size).toBe(1);
		expect(await second).toBe(9);
	});

	it('drops the least recently used when it is full, and a use counts', async () => {
		const m = new Memo<string>(2);
		const made: string[] = [];
		const ask = (k: string) => m.get(k, () => (made.push(k), Promise.resolve(k)));
		await ask('a');
		await ask('b');
		await ask('a'); // a is now the more recent
		await ask('c'); // b goes, not a
		expect(m.size).toBe(2);
		made.length = 0;
		await ask('a');
		expect(made).toEqual([]);
		await ask('b');
		expect(made).toEqual(['b']);
	});

	it('can be emptied', async () => {
		const m = new Memo<number>(2);
		await m.get('a', () => Promise.resolve(1));
		m.clear();
		expect(m.size).toBe(0);
	});

	it('holds at least one', () => {
		expect(() => new Memo(0)).toThrow();
		expect(() => new Memo(1.5)).toThrow();
	});
});
