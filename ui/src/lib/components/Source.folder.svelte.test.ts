// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';

// RecordDialog is replaced by something that only keeps the folder it was given
const seen: string[] = [];
vi.mock('./RecordDialog.svelte', async () => {
	const stub = await import('./RecordDialogStub.svelte');
	return { default: stub.default };
});
import Source from './Source.svelte';
import { setSeen } from './RecordDialogStub.svelte';

let m: ReturnType<typeof mount> | null = null;
afterEach(() => {
	if (m) unmount(m);
	m = null;
	document.body.innerHTML = '';
	seen.length = 0;
});

describe('Source, Record… after browsing another folder', () => {
	it('saves in the folder that was browsed, not the one of the recording that is open', () => {
		setSeen((f) => seen.push(f));
		const sources = [
			{ name: '', path: '/data/open-one', missing: false },
			{ name: 'other', path: '/data/browsed', missing: false }
		];
		const props = $state({
			items: [{ id: 'x' }],
			selected: 'timit/sa1',
			sources,
			source: 'other', // browsed to
			recordable: true,
			onCancel: () => {
				props.source = ''; // leaving the list puts the view back in the folder of the recording that is open
			}
		});
		m = mount(Source, { target: document.body, props });
		flushSync();
		(document.querySelector('button.source-open') as HTMLButtonElement).click();
		flushSync();
		const rec = Array.from(document.querySelectorAll('dialog button')).find((b) => b.textContent?.trim() === 'Record…') as HTMLButtonElement;
		rec.click();
		flushSync();
		expect(seen.at(-1)).toBe('/data/browsed');
	});
});
