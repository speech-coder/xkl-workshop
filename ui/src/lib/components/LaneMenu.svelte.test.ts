// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import { laneTools } from '../tiers/lanes';
import LaneMenu from './LaneMenu.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

function show(over: Partial<Parameters<typeof laneTools>[0]> = {}) {
	const chosen: string[] = [];
	let closed = 0;
	const tools = laneTools({ names: ['words', 'LM', 'LmMods'], lane: 'LM', modifiedBy: { LM: ['LmMods'] }, blocked: null, ...over });
	mounted.push(mount(LaneMenu, { target: document.body, props: { lane: 'LM', x: 10, y: 20, tools, onChoose: (c: string) => chosen.push(c), onClose: () => closed++ } }));
	flushSync();
	const items = () => Array.from(document.querySelectorAll<HTMLButtonElement>('[role=menuitem]'));
	return { chosen, closed: () => closed, items, byCommand: (c: string) => document.querySelector<HTMLButtonElement>(`[data-command=${c}]`)! };
}

describe('LaneMenu', () => {
	it('lists the five commands of the lane, labelled for the lane, at the place asked', () => {
		const { items } = show();
		expect(items().map((b) => b.textContent)).toEqual(['Add lane…', 'Properties…', 'Move up', 'Move down', 'Delete lane…']);
		const menu = document.querySelector<HTMLElement>('[role=menu]')!;
		expect(menu.getAttribute('aria-label')).toBe('Commands for the lane LM');
		expect(menu.style.left).toBe('10px');
		expect(menu.style.top).toBe('20px');
	});

	it('dims what cannot act and says why on the item and on the button', () => {
		const { byCommand } = show();
		const del = byCommand('delete');
		expect(del.disabled).toBe(true);
		expect(del.title).toBe('LmMods modifies LM. Delete it first.');
		expect(del.parentElement!.title).toBe(del.title);
		expect(byCommand('up').disabled).toBe(false);
	});

	it('says which was chosen, and does not for a dimmed one', () => {
		const { byCommand, chosen } = show();
		byCommand('down').click();
		byCommand('delete').click();
		expect(chosen).toEqual(['down']);
	});

	it('every command is dimmed with the one reason when the annotation cannot be changed', () => {
		const { items } = show({ blocked: 'Save or undo your edits first' });
		for (const b of items()) {
			expect(b.disabled).toBe(true);
			expect(b.title).toBe('Save or undo your edits first');
		}
	});

	it('closes on Escape and on a press outside, and the focus starts on the first command that can act', () => {
		const { closed, byCommand } = show();
		expect(document.activeElement).toBe(byCommand('add'));
		byCommand('add').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
		expect(closed()).toBe(1);
		window.dispatchEvent(new Event('pointerdown'));
		document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));
		expect(closed()).toBeGreaterThanOrEqual(2);
	});
});
