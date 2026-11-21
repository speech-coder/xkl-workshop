/**
 * The key each command of the toolbar has, as the toolbar's tooltips name it. The keys themselves are the dispatcher's
 * (the page's key handler, and the list `?` shows from timeline/keys.ts); a test holds this table to that list, so a key
 * that is changed there and not here fails, and a tooltip cannot promise a key that does nothing.
 */
export const TOOL_KEYS = {
	undo: 'Ctrl+Z',
	redo: 'Ctrl+Shift+Z',
	label: 'F2',
	insert: 'Insert',
	merge: 'Ctrl+J',
	cut: 'Ctrl+X',
	copy: 'Ctrl+C',
	paste: 'Ctrl+V',
	delete: 'Delete',
	find: 'Ctrl+F',
	nesting: 'F8',
	save: 'Ctrl+S',
	toolSelect: 'Alt+S',
	toolInsert: 'Alt+I',
	toolAdjust: 'Alt+A',
	toolDelete: 'Alt+D'
} as const;
export type ToolKey = keyof typeof TOOL_KEYS;
