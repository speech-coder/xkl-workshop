import { describe, expect, it } from 'vitest';
import { bareReason, canMakeAnother, newAnnotationButton, toolbarShown } from './bare';

const ok = { selected: true, loaded: true, failed: false, sets: 1, lanes: 3 };

describe('bareReason', () => {
	it('says a recording with no annotation has none, and an annotation with no lanes has none', () => {
		expect(bareReason({ ...ok, sets: 0, lanes: 0 })).toBe('This recording has no annotation yet');
		expect(bareReason({ ...ok, lanes: 0 })).toBe('This annotation has no lanes');
	});
	it('says nothing when there is something to edit, or when it cannot be known yet', () => {
		expect(bareReason(ok)).toBeNull();
		expect(bareReason({ ...ok, sets: 0, lanes: 0, selected: false })).toBeNull();
		expect(bareReason({ ...ok, sets: 0, lanes: 0, loaded: false })).toBeNull();
		expect(bareReason({ ...ok, sets: 0, lanes: 0, failed: true })).toBeNull();
	});
});

describe('newAnnotationButton', () => {
	it('is on, or dimmed with the reason: a save under way first, then the open form', () => {
		expect(newAnnotationButton({ saving: false, open: false })).toEqual({ off: false, title: 'Make another annotation of this recording from a schema' });
		expect(newAnnotationButton({ saving: true, open: false })).toEqual({ off: true, title: 'Wait: the edits are being saved' });
		expect(newAnnotationButton({ saving: true, open: true }).title).toBe('Wait: the edits are being saved');
		expect(newAnnotationButton({ saving: false, open: true })).toEqual({ off: true, title: 'The form that makes another annotation is open' });
	});
});
describe('toolbarShown and canMakeAnother', () => {
	it('shows the toolbar over lanes, and over none only when an annotation can be made', () => {
		expect(toolbarShown({ lanes: 2, bare: null, canCreate: false })).toBe(true);
		expect(toolbarShown({ lanes: 0, bare: 'x', canCreate: true })).toBe(true);
		expect(toolbarShown({ lanes: 0, bare: 'x', canCreate: false })).toBe(false);
		expect(toolbarShown({ lanes: 0, bare: null, canCreate: true })).toBe(false);
	});
	it('offers a new annotation where they can be made, unless the one on show is read-only (none on show is not)', () => {
		expect(canMakeAnother({ canCreate: true, sets: 0, readOnly: '' })).toBe(true);
		expect(canMakeAnother({ canCreate: true, sets: 1, readOnly: '' })).toBe(true);
		expect(canMakeAnother({ canCreate: true, sets: 1, readOnly: 'the folder cannot be written' })).toBe(false);
		expect(canMakeAnother({ canCreate: false, sets: 0, readOnly: '' })).toBe(false);
	});
});
