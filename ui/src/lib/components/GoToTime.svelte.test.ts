// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import GoToTime from './GoToTime.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function show(open = true, durationMs: number | null = 10_500) {
	const calls = { go: [] as number[], closed: 0 };
	mounted.push(
		mount(GoToTime, {
			target: document.body,
			props: { open, durationMs, onGo: (ms: number) => calls.go.push(ms), onClose: () => calls.closed++ }
		})
	);
	flushSync();
	const dialog = document.querySelector('dialog') as HTMLDialogElement;
	const input = dialog.querySelector('input') as HTMLInputElement;
	const type = (text: string) => {
		input.value = text;
		input.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};
	const submit = () => {
		dialog.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
		flushSync();
	};
	return { dialog, input, type, submit, calls };
}

describe('GoToTime', () => {
	it('has a title of its own, and is labelled by it', () => {
		const { dialog } = show();
		const title = dialog.querySelector('h2')!;
		expect(title.textContent).toBe('Go to time');
		expect(dialog.getAttribute('aria-labelledby')).toBe(title.id);
		// not the engine's "JavaScript - wails://localhost/": nothing here is window.prompt
		expect(dialog.textContent).not.toMatch(/JavaScript|wails/i);
	});

	it('opens modally when asked, and not before', () => {
		expect(show(false).dialog.open).toBe(false);
		document.body.innerHTML = '';
		expect(show(true).dialog.open).toBe(true);
	});

	it('shows how long the recording is, in seconds', () => {
		const { dialog } = show(true, 2924.8125);
		expect(dialog.querySelector('.length')!.textContent).toBe('The recording is 2.925 s long.');
	});

	it('says nothing about a length when there is no recording', () => {
		expect(show(true, null).dialog.querySelector('.length')).toBeNull();
	});

	it('asks for seconds: 10.500 is 10 seconds and 500 milliseconds', () => {
		const { dialog, type, submit, calls } = show();
		expect(dialog.querySelector('label span')!.textContent).toMatch(/seconds.*10\.500 is 10 s 500 ms/);
		type('10.500');
		submit();
		expect(calls.go).toEqual([10500]);
	});

	it('takes milliseconds when they are said to be', () => {
		const { type, submit, calls } = show();
		type('9500 ms');
		submit();
		expect(calls.go).toEqual([9500]);
	});

	it('takes 5 s as it takes 5000 ms, and says both are accepted', () => {
		const { dialog, type, submit, calls } = show();
		const hint = dialog.querySelector('label span')!.textContent!;
		expect(hint).toContain('10.500 s');
		expect(hint).toContain('10500 ms');
		type('5 s');
		submit();
		type('5000 ms');
		submit();
		expect(calls.go).toEqual([5000, 5000]);
	});

	it('takes a decimal comma', () => {
		const { type, submit, calls } = show();
		type('10,5');
		submit();
		expect(calls.go).toEqual([10500]);
	});

	it('accepts the very end of the recording, to the millisecond', () => {
		const { type, submit, calls } = show(true, 2924.8125);
		type('2.925');
		submit();
		expect(calls.go).toEqual([2925]);
	});

	it('says what is wrong and stays open when the text is not a time', () => {
		const { dialog, type, submit, calls } = show();
		type('soon');
		submit();
		expect(calls.go).toEqual([]);
		const alert = dialog.querySelector('[role="alert"]')!;
		expect(alert.textContent).toContain('"soon" is not a time');
		expect(alert.textContent).toMatch(/10\.500 s.*10500 ms/);
		expect(dialog.querySelector('input')!.getAttribute('aria-invalid')).toBe('true');
		expect(dialog.open).toBe(true);
	});

	it('refuses a time past the end, and says how long the recording is', () => {
		// 32400 used to mean milliseconds; it is 9 hours now, and the dialog does not go there.
		const { dialog, type, submit, calls } = show();
		type('32400');
		submit();
		expect(calls.go).toEqual([]);
		expect(dialog.querySelector('[role="alert"]')!.textContent).toContain('past the end: the recording is 10.500 s long');
		expect(dialog.open).toBe(true);
	});

	it('refuses a negative time', () => {
		const { dialog, type, submit, calls } = show();
		type('-1');
		submit();
		expect(calls.go).toEqual([]);
		expect(dialog.querySelector('[role="alert"]')!.textContent).toContain('Times start at 0');
	});

	it('has no end to check when there is no recording', () => {
		const { type, submit, calls } = show(true, null);
		type('99999');
		submit();
		expect(calls.go).toEqual([99_999_000]);
	});

	it('Cancel closes through the owner', () => {
		const { dialog, calls } = show();
		(dialog.querySelectorAll('button')[0] as HTMLButtonElement).click();
		expect(calls.closed).toBe(1);
		expect(calls.go).toEqual([]);
	});

	it('Escape closes through the owner too, instead of the element closing by itself', () => {
		const { dialog, calls } = show();
		const e = new Event('cancel', { cancelable: true });
		dialog.dispatchEvent(e);
		expect(e.defaultPrevented).toBe(true);
		expect(calls.closed).toBe(1);
	});
});
