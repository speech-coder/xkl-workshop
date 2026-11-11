// @vitest-environment happy-dom
import { createRawSnippet, flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import AnnotationPane from './AnnotationPane.svelte';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});

const part = (name: string) => createRawSnippet(() => ({ render: () => `<div data-part="${name}">${name}</div>` }));

function show(props: Record<string, unknown>) {
	mounted.push(mount(AnnotationPane, { target: document.body, props: { toolbar: part('toolbar'), bars: part('bars'), lanes: part('lanes'), notes: part('notes'), ...props } as never }));
	flushSync();
	return Array.from(document.querySelectorAll<HTMLElement>('[data-part]')).map((e) => e.dataset.part);
}

describe('AnnotationPane', () => {
	it('draws the toolbar, the bars, the lanes and the notes, in that order, when the annotations are shown', () => {
		expect(show({ shown: true })).toEqual(['toolbar', 'bars', 'lanes', 'notes']);
	});
	it('draws nothing at all, the toolbar included, when they are not: the toolbar is visible only when the lanes are', () => {
		expect(show({ shown: false })).toEqual([]);
		expect(document.querySelector('section')).toBeNull();
	});
	it('brings all of it back together, and takes all of it away together', () => {
		const props = $state({ shown: true, toolbar: part('toolbar'), lanes: part('lanes') });
		mounted.push(mount(AnnotationPane, { target: document.body, props: props as never }));
		flushSync();
		const parts = () => Array.from(document.querySelectorAll<HTMLElement>('[data-part]')).map((e) => e.dataset.part);
		expect(parts()).toEqual(['toolbar', 'lanes']);
		props.shown = false;
		flushSync();
		expect(parts()).toEqual([]);
		props.shown = true;
		flushSync();
		expect(parts()).toEqual(['toolbar', 'lanes']);
	});
	it('leaves out a part it is not given, and is a labelled region of the page', () => {
		expect(show({ shown: true, bars: undefined, notes: undefined })).toEqual(['toolbar', 'lanes']);
		expect(document.querySelector('section')!.getAttribute('aria-label')).toBe('Annotations');
	});
});
