// @vitest-environment happy-dom
import { createRawSnippet, flushSync, mount, unmount, type Component } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import type { AnnotationSchema } from '../api/client';
import ChoiceDialog from './ChoiceDialog.svelte';
import DialogActions from './DialogActions.svelte';
import GoToTime from './GoToTime.svelte';
import KeyHelp from './KeyHelp.svelte';
import LaneDialog from './LaneDialog.svelte';
import NewAnnotation from './NewAnnotation.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const on = <P extends Record<string, any>>(c: Component<P>, props: P) => {
	mounted.push(mount(c, { target: document.body, props }));
	flushSync();
};
const row = () => Array.from(document.querySelectorAll('dialog .actions button')).map((b) => b.textContent!.trim());

describe('DialogActions', () => {
	it('holds the buttons it is given, in a row of its own, and can be flush', () => {
		const kids = createRawSnippet(() => ({ render: () => '<span><button>Cancel</button><button class="primary">Go</button></span>' }));
		on(DialogActions, { children: kids, flush: true });
		expect(document.querySelector('.actions')!.classList.contains('flush')).toBe(true);
		expect(document.querySelectorAll('.actions button')).toHaveLength(2);
	});
});

describe('the buttons of every dialog end at the bottom right, the action last', () => {
	const schema: AnnotationSchema = { id: '0190a1c2-5b3e-7000-8000-0000000000d2', revision: 1, name: 'S', short_name: 's', lanes: [{ name: 'words', kind: 'interval' }] };
	it('go-to-time: Cancel, Go', () => {
		on(GoToTime, { open: true, durationMs: 1000 });
		expect(row()).toEqual(['Cancel', 'Go']);
	});
	it('the lane form: Cancel, Add', () => {
		on(LaneDialog, { open: true, mode: 'add', lanes: ['a'] });
		expect(row()).toEqual(['Cancel', 'Add']);
	});
	it('the new-annotation form: Cancel, Create (in the page, Create alone)', () => {
		on(NewAnnotation, { schemas: [schema], recording: 'r', hasAnnotation: true, onCancel: () => {} });
		expect(row()).toEqual(['Cancel', 'Create']);
		document.body.innerHTML = '';
		on(NewAnnotation, { schemas: [schema], recording: 'r' });
		expect(Array.from(document.querySelectorAll('.actions button')).map((b) => b.textContent!.trim())).toEqual(['Create']);
	});
	it('the lane form: Cancel waits while its change is being written, as Escape does', () => {
		on(LaneDialog, { open: true, mode: 'add', lanes: ['a'], busy: true });
		expect((document.querySelector('dialog .actions .cancel') as HTMLButtonElement).disabled).toBe(true);
	});
	it('a question: the answers in a list, and Cancel at the foot, last', () => {
		on(ChoiceDialog, { open: true, title: 'Q', choices: [{ value: 'a', label: 'Do A' }] });
		expect(row()).toEqual(['Cancel']);
		expect(document.querySelector('.choices')!.textContent).toContain('Do A');
		expect(document.querySelector('.choices')!.querySelector('[data-choice=cancel]')).toBeNull();
		expect(document.querySelector('dialog .actions [data-choice=cancel]')).not.toBeNull();
	});
	it('the keys list: Close', () => {
		on(KeyHelp, { open: true });
		expect(row()).toEqual(['Close']);
	});
});
