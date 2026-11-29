/**
 * Whether the annotation area has nothing to edit, and why: the sentence the toolbar says, or null when there is something to edit
 * (or when it cannot be said yet: the recording is not chosen, its annotations have not been read, or could not be). With nothing to
 * edit the area shows its toolbar all the same, and the one thing it offers is making an annotation.
 */
export function bareReason(s: { selected: boolean; loaded: boolean; failed: boolean; sets: number; lanes: number }): string | null {
	if (!s.selected || !s.loaded || s.failed) return null;
	if (s.sets === 0) return 'This recording has no annotation yet';
	if (s.lanes === 0) return 'This annotation has no lanes';
	return null;
}

/**
 * Whether the toolbar is drawn over the annotation lanes: there are lanes, or there are none and an annotation can be made (a read-only
 * corpus says so in words instead). Making another one is offered when annotations can be made here, and the one on show is not
 * read-only; with none on show there is nothing to be read-only.
 */
export function toolbarShown(s: { lanes: number; bare: string | null; canCreate: boolean }): boolean {
	return s.lanes > 0 || (s.bare !== null && s.canCreate);
}
/** The header's New annotation button: dimmed while a save is under way (it switches to the new annotation) or while its form is open. */
export function newAnnotationButton(s: { saving: boolean; open: boolean }): { off: boolean; title: string } {
	if (s.saving) return { off: true, title: 'Wait: the edits are being saved' };
	if (s.open) return { off: true, title: 'The form that makes another annotation is open' };
	return { off: false, title: 'Make another annotation of this recording from a schema' };
}
export function canMakeAnother(s: { canCreate: boolean; sets: number; readOnly: string }): boolean {
	return s.canCreate && (s.sets === 0 || s.readOnly === '');
}
