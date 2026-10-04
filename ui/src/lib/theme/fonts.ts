/**
 * Fonts for the canvas lanes. HTML text takes `var(--font-ui)` and friends from CSS; a canvas
 * takes a font as a string and cannot follow a variable, so the lanes read the same tokens
 * from the computed style and build the string here. One definition of the stacks (fonts.css),
 * two ways of reading it.
 */
export type FontRole = 'ui' | 'code' | 'annotation';

/** What a canvas uses when the tokens are not there (a test, or the stylesheet missing). */
const FALLBACK: Record<FontRole, string> = {
	ui: 'system-ui, sans-serif',
	code: 'ui-monospace, monospace',
	annotation: 'serif'
};

export function canvasFont(
	style: Pick<CSSStyleDeclaration, 'getPropertyValue'>,
	size: string,
	role: FontRole = 'ui'
): string {
	const stack = style.getPropertyValue(`--font-${role}`).trim() || FALLBACK[role];
	return `${size} ${stack}`;
}

/**
 * Calls `onChange` whenever a font face finishes loading, and returns how to stop. A canvas
 * draws once with whatever font is ready; text drawn before a face arrived stays in the
 * fallback until something redraws it, and nothing else would.
 */
export function onFontsLoaded(
	onChange: () => void,
	fonts: Pick<FontFaceSet, 'addEventListener' | 'removeEventListener'> | undefined = typeof document === 'undefined'
		? undefined
		: document.fonts
): () => void {
	if (!fonts) return () => {};
	fonts.addEventListener('loadingdone', onChange);
	return () => fonts.removeEventListener('loadingdone', onChange);
}
