import { describe, expect, it } from 'vitest';
import { deleteTool, describeSelection, insertTool, mergeTool, type Selection, type ToolbarState } from './toolbar';

const iv: Selection = { item: 1, lane: 'words', kind: 'interval', label: 'a' };
const lm: Selection = { item: 3, lane: 'LM', kind: 'point', label: 'V' };
const state = (over: Partial<ToolbarState> = {}): ToolbarState => ({ editMode: true, editKind: 'interval', editLane: 1, editLaneName: 'words', selection: iv, ...over });

describe('what the selection is called', () => {
	it('is what the delete question calls it', () => {
		expect(describeSelection(iv)).toBe('the label "a" of words');
		expect(describeSelection({ ...iv, label: '', empty: 'silence' })).toBe('the silence stretch of words');
		expect(describeSelection({ ...iv, label: ' ' })).toBe('the unlabeled stretch of words');
		expect(describeSelection(lm)).toBe('the landmark "V" of LM');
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

describe('Delete', () => {
	it('acts on the selection in the lane being edited, and says what it does to it', () => {
		expect(deleteTool(state())).toEqual({ enabled: true, title: 'Delete the label "a" of words (Delete). You confirm first.' });
		expect(deleteTool(state({ editKind: 'point', editLane: 3, editLaneName: 'LM', selection: lm })).enabled).toBe(true);
	});
	it('is dimmed, with the reason, while viewing, with nothing selected, and with the selection in another lane', () => {
		expect(deleteTool(state({ editMode: false })).enabled).toBe(false);
		expect(deleteTool(state({ editMode: false })).title).toMatch(/Click Edit/);
		expect(deleteTool(state({ selection: null })).title).toMatch(/Select an item to/);
		const other = deleteTool(state({ selection: lm }));
		expect(other.enabled).toBe(false);
		expect(other.title).toBe("The selection is in LM. Click that lane's name.");
	});
});

describe('a run of labels is selected (design 18, T5)', () => {
	const run: Selection = { ...iv, run: 3 };
	it('dims what acts on one label, saying how many are selected and what to do', () => {
		const t = deleteTool(state({ selection: run }));
		expect(t.enabled).toBe(false);
		expect(t.title).toMatch(/^3 labels selected\. Click one label to /);
	});
	it('Merge is for a run: it merges them into one, and asks first', () => {
		expect(mergeTool(state({ selection: run }))).toEqual({ enabled: true, title: 'Merge 3 labels of words into one (Ctrl+J). You confirm first.' });
	});
	it('does not change a single selection, or a run of one', () => {
		expect(deleteTool(state({ selection: { ...iv, run: 1 } })).enabled).toBe(true);
		expect(deleteTool(state({ selection: { ...iv, run: undefined } })).enabled).toBe(true);
	});
});
