import { describe, expect, it } from 'vitest';
import { copyTool, cutTool, deleteTool, describeSelection, insertTool, labelTool, mergeTool, pasteTool, type Selection, type ToolbarState } from './toolbar';

const iv: Selection = { item: 1, lane: 'words', kind: 'interval', label: 'a' };
const lm: Selection = { item: 3, lane: 'LM', kind: 'point', label: 'V' };
const state = (over: Partial<ToolbarState> = {}): ToolbarState => ({ editMode: true, editKind: 'interval', editLane: 1, editLaneName: 'words', selection: iv, clipLabel: null, ...over });

describe('what the selection is called', () => {
	it('is what the delete question calls it', () => {
		expect(describeSelection(iv)).toBe('the label "a" of words');
		expect(describeSelection({ ...iv, label: '', empty: 'silence' })).toBe('the silence stretch of words');
		expect(describeSelection({ ...iv, label: ' ' })).toBe('the unlabeled stretch of words');
		expect(describeSelection(lm)).toBe('the landmark "V" of LM');
	});
});

describe('Label', () => {
	it('is for the selection, of any lane, and says which', () => {
		expect(labelTool(state()).enabled).toBe(true);
		expect(labelTool(state()).title).toBe('Change the label of the label "a" of words (F2)');
		expect(labelTool(state({ selection: lm, editKind: 'point' })).title).toBe('Change the label of the landmark "V" of LM (F2)');
		// in another lane than the one being edited: the lane then becomes the one being edited, as F2 always did
		expect(labelTool(state({ selection: lm })).enabled).toBe(true);
	});
	it('is dimmed with the reason when nothing is selected, or when not editing', () => {
		expect(labelTool(state({ selection: null }))).toEqual({ enabled: false, title: 'Select an item to change its label (F2)' });
		expect(labelTool(state({ editMode: false }))).toEqual({ enabled: false, title: 'Click Edit to change a label' });
	});
});

describe('Insert', () => {
	it('says what it will do in the lane being edited', () => {
		expect(insertTool(state()).title).toBe('Cut the interval at the cursor, in words (Insert)');
		expect(insertTool(state({ editKind: 'point', editLaneName: 'LM', editLane: 3 })).title).toBe('Insert a landmark at the cursor, in LM (Insert)');
		expect(insertTool(state()).enabled).toBe(true);
	});
	it('is dimmed with the reason while viewing, and with no lane being edited', () => {
		expect(insertTool(state({ editMode: false }))).toEqual({ enabled: false, title: 'Click Edit to insert' });
		const none = insertTool(state({ editKind: null, editLane: null, editLaneName: null }));
		expect(none.enabled).toBe(false);
		expect(none.title).toMatch(/Click a lane name/);
	});
});

describe('Merge', () => {
	it('is for the selected interval of an interval lane being edited', () => {
		expect(mergeTool(state())).toEqual({ enabled: true, title: 'Merge the label "a" of words with the next (Ctrl+J)' });
	});
	it('is dimmed, and says why: viewing, a landmark lane, nothing selected, a landmark selected, the selection in another lane', () => {
		expect(mergeTool(state({ editMode: false })).title).toMatch(/Click Edit/);
		expect(mergeTool(state({ editKind: 'point' })).title).toMatch(/interval lane/);
		expect(mergeTool(state({ selection: null })).title).toMatch(/Select an interval/);
		expect(mergeTool(state({ selection: lm })).title).toMatch(/Select an interval/);
		const other = mergeTool(state({ selection: { ...iv, item: 2, lane: 'phones' } }));
		expect(other.enabled).toBe(false);
		expect(other.title).toBe("The selection is in phones. Click that lane's name.");
		for (const t of [state({ editMode: false }), state({ editKind: 'point' }), state({ selection: null }), state({ selection: lm })]) expect(mergeTool(t).enabled).toBe(false);
	});
});

describe('Cut and Delete', () => {
	it('act on the selection in the lane being edited, and say what they do to it', () => {
		expect(deleteTool(state())).toEqual({ enabled: true, title: 'Delete the label "a" of words (Delete). You confirm first.' });
		expect(cutTool(state()).title).toBe('Cut the label "a" of words. The interval stays, unlabeled (Ctrl+X)');
		const point = state({ editKind: 'point', editLane: 3, editLaneName: 'LM', selection: lm });
		expect(cutTool(point).title).toBe('Cut the landmark "V" of LM. The landmark is removed (Ctrl+X)');
		expect(deleteTool(point).enabled).toBe(true);
	});
	it('are dimmed, with the reason, while viewing, with nothing selected, and with the selection in another lane', () => {
		for (const tool of [cutTool, deleteTool]) {
			expect(tool(state({ editMode: false })).enabled).toBe(false);
			expect(tool(state({ editMode: false })).title).toMatch(/Click Edit/);
			expect(tool(state({ selection: null })).title).toMatch(/Select an item to/);
			const other = tool(state({ selection: lm }));
			expect(other.enabled).toBe(false);
			expect(other.title).toBe("The selection is in LM. Click that lane's name.");
		}
	});
});

describe('Copy and Paste', () => {
	it('Copy works while viewing and from any lane; it needs a selection', () => {
		expect(copyTool(state({ editMode: false, selection: lm }))).toEqual({ enabled: true, title: 'Copy the landmark "V" of LM (Ctrl+C)' });
		expect(copyTool(state({ selection: null })).enabled).toBe(false);
	});
	it('Paste needs Edit mode and something copied, and says what it will paste', () => {
		expect(pasteTool(state({ editMode: false, clipLabel: 'a' })).title).toMatch(/Click Edit/);
		expect(pasteTool(state()).title).toBe('Nothing copied yet');
		expect(pasteTool(state({ clipLabel: 'a' }))).toEqual({ enabled: true, title: 'Paste "a" (Ctrl+V): landmarks at the cursor, intervals into the selection' });
	});
});

describe('a run of labels is selected (design 18, T5)', () => {
	const run: Selection = { ...iv, run: 3 };
	it('dims what acts on one label, saying how many are selected and what to do', () => {
		for (const tool of [labelTool, cutTool, deleteTool, copyTool, pasteTool]) {
			const t = tool(state({ selection: run, clipLabel: 'a' }));
			expect(t.enabled).toBe(false);
			expect(t.title).toMatch(/^3 labels selected\. Click one label to /);
		}
	});
	it('Merge is for a run: it merges them into one, and asks first', () => {
		expect(mergeTool(state({ selection: run }))).toEqual({ enabled: true, title: 'Merge 3 labels of words into one (Ctrl+J). You confirm first.' });
	});
	it('does not change a single selection, or a run of one', () => {
		expect(labelTool(state({ selection: { ...iv, run: 1 } })).enabled).toBe(true);
		expect(labelTool(state({ selection: { ...iv, run: undefined } })).enabled).toBe(true);
	});
});
