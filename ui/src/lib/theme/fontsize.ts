/**
 * The interface's font size, from the settings file (`ui.font_size`, pixels). The page's text is in rem, so the
 * root element's size scales all of it; 0 (not chosen) puts the page's own size back.
 */
export function applyFontSize(px: number, root: HTMLElement = document.documentElement): void {
	if (Number.isFinite(px) && px > 0) root.style.fontSize = `${px}px`;
	else root.style.removeProperty('font-size');
}
