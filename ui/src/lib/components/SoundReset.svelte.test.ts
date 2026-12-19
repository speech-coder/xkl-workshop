// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import SoundReset from './SoundReset.svelte';

const mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.splice(0).forEach((m) => unmount(m));
	document.body.innerHTML = '';
});
const settle = async () => {
	for (let i = 0; i < 5; i++) await Promise.resolve();
	flushSync();
};

describe('SoundReset', () => {
	it('asks the shell once, says it is busy meanwhile, and hands on the answer', async () => {
		let answer!: (r: Response) => void;
		const doFetch = vi.fn(() => new Promise<Response>((r) => (answer = r)));
		const got: [string, boolean][] = [];
		mounted.push(mount(SoundReset, { target: document.body, props: { doFetch, onReset: (t: string, ok: boolean) => got.push([t, ok]) } }));
		flushSync();
		const b = document.querySelector('button') as HTMLButtonElement;
		expect(b.textContent?.trim()).toBe('Reset sound');
		b.click();
		flushSync();
		expect(b.disabled).toBe(true);
		expect(b.textContent?.trim()).toBe('Resetting the sound…');
		b.click(); // disabled: nothing more is asked
		expect(doFetch).toHaveBeenCalledTimes(1);
		answer(new Response('A new PulseAudio (pid 9) is running and answers.', { status: 200, headers: { 'Content-Type': 'text/plain' } }));
		await settle();
		expect(got).toEqual([['A new PulseAudio (pid 9) is running and answers.', true]]);
		expect(b.disabled).toBe(false);
		expect(b.textContent?.trim()).toBe('Reset sound');
	});
});
