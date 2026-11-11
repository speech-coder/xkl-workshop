/**
 * The bookkeeping of several views on one page (design 15, WS1): how many there may be, how they are laid out, which one the keyboard acts on
 * after one is closed. Pure, so the rules are tested without a window.
 */

/** Up to twelve (eight at first, design 09; raised for comparing more time slices on one page). */
export const MAX_CARDS = 12;

/** The width below which a column of views is too narrow to read two panels of lanes. */
export const MIN_CARD_WIDTH = 560;

export type Columns = 'auto' | 1 | 2 | 3 | 4;

/**
 * How many columns the grid of views has. Automatic: one view is one column, up to four are two, up to six are three, more are four; a
 * chosen number is that many. Either way never more than the window has room for (a column is at least MIN_CARD_WIDTH wide) and never more
 * than there are views.
 */
export function columnsFor(count: number, choice: Columns, windowWidth: number): number {
	const wanted = choice === 'auto' ? (count <= 1 ? 1 : count <= 4 ? 2 : count <= 6 ? 3 : 4) : choice;
	const room = Math.max(1, Math.floor(windowWidth / MIN_CARD_WIDTH));
	return Math.max(1, Math.min(wanted, room, Math.max(1, count)));
}

/**
 * The view that is active after the view at `removed` is closed, of `count` views before it was: the one that takes its place, or the last
 * if it was the last; a view that is before it is where it was, and one after it has moved up by one.
 */
export function nextActive(active: number, removed: number, count: number): number {
	if (active > removed) return active - 1;
	if (active === removed) return Math.min(removed, count - 2);
	return active;
}

/** What the rules below need to know of a view. */
export interface ViewState {
	/** The recording shown, and the annotation (its file) on show. */
	selected: string | null;
	annotation: string | null;
	editMode: boolean;
	dirty: boolean;
	/** How many edits are not saved. */
	unsaved: number;
}

/**
 * Another view that holds this view's annotation: it is being edited there, or has edits not saved. An annotation is edited in one view at a
 * time (design 15, §5.5): the others show it, and cannot go into Edit mode until that one has saved or left it. Two views of one recording
 * that show different annotations of it do not hold each other's.
 */
export function editingElsewhere<T extends ViewState>(views: readonly T[], view: T, annotation: string | null = view.annotation): T | null {
	if (annotation === null) return null;
	return views.find((c) => c !== view && c.selected === view.selected && c.annotation === annotation && (c.editMode || c.unsaved > 0)) ?? null;
}

/** The views to read their annotations again after `saved` saved its own: the others of that recording, unless they have edits of their own. */
export function viewsToReload<T extends ViewState>(views: readonly T[], saved: T): T[] {
	return views.filter((c) => c !== saved && c.selected !== null && c.selected === saved.selected && !c.dirty);
}

