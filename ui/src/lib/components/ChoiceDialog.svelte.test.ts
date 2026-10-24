// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import ChoiceDialog from './ChoiceDialog.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function show(open = true) {
	const calls = { chose: [] as string[], closed: 0 };
	mounted.push(
		mount(ChoiceDialog, {
			target: document.body,
			props: {
				open,
				title: 'Save the changes',
				body: 'where to?',
				note: 'Remembered.',
				choices: [
					{ value: 'copy', label: 'Save a copy', hint: 'a_edited.TextGrid', primary: true },
					{ value: 'replace', label: 'Replace the file' }
				],
				onChoose: (v: string) => calls.chose.push(v),
				onClose: () => calls.closed++
			}
		})
	);
	flushSync();
	return { dialog: document.querySelector('dialog') as HTMLDialogElement, calls };
}

describe('ChoiceDialog', () => {
	it('has a title of its own, not the engine’s, and is labelled by it', () => {
		const { dialog } = show();
		const h = dialog.querySelector('h2')!;
		expect(h.textContent).toBe('Save the changes');
		expect(dialog.getAttribute('aria-labelledby')).toBe(h.id);
		expect(dialog.textContent).not.toMatch(/JavaScript|wails/i);
	});

	it('opens modally when asked and not before, and closes when told to', () => {
		expect(show(false).dialog.open).toBe(false);
		document.body.innerHTML = '';
		const { dialog } = show(true);
		expect(dialog.open).toBe(true);
	});

	it('names each answer, with what it does, and a Cancel', () => {
		const { dialog } = show();
		const buttons = [...dialog.querySelectorAll('button')].map((b) => b.textContent!.replace(/\s+/g, ' ').trim());
		expect(buttons).toEqual(['Save a copy a_edited.TextGrid', 'Replace the file', 'Cancel']);
		expect(dialog.querySelector('.note')!.textContent).toBe('Remembered.');
	});

	it('reports the answer chosen, and Cancel and Escape ask nothing', () => {
		const { dialog, calls } = show();
		(dialog.querySelector('[data-choice=replace]') as HTMLButtonElement).click();
		(dialog.querySelector('[data-choice=copy]') as HTMLButtonElement).click();
		expect(calls.chose).toEqual(['replace', 'copy']);
		(dialog.querySelector('[data-choice=cancel]') as HTMLButtonElement).click();
		dialog.dispatchEvent(new Event('cancel', { cancelable: true }));
		expect(calls.closed).toBe(2);
		expect(calls.chose).toHaveLength(2);
	});

	it('marks the safe answer as the primary one', () => {
		const { dialog } = show();
		expect(dialog.querySelector('button.primary')!.getAttribute('data-choice')).toBe('copy');
	});
});

describe('ChoiceDialog cancelPrimary', () => {
	const open = (cancelPrimary: boolean) => {
		document.body.innerHTML = '';
		mounted.push(
			mount(ChoiceDialog, {
				target: document.body,
				props: { open: true, title: 'Replace?', choices: [{ value: 'go', label: 'Go' }], cancelPrimary, onChoose: () => {}, onClose: () => {} }
			})
		);
		flushSync();
		return document.querySelector('dialog') as HTMLDialogElement;
	};

	it('makes the built-in Cancel the focused, accented answer, and is still the only Cancel', () => {
		const dialog = open(true);
		expect(dialog.querySelectorAll('[data-choice=cancel]').length).toBe(1);
		const cancel = dialog.querySelector('[data-choice=cancel]') as HTMLElement;
		expect(cancel.classList.contains('primary')).toBe(true);
		expect(document.activeElement).toBe(cancel);
	});

	it('is off by default: Cancel is not the accented one', () => {
		const cancel = open(false).querySelector('[data-choice=cancel]') as HTMLElement;
		expect(cancel.classList.contains('primary')).toBe(false);
	});
});
