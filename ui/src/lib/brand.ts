/**
 * The product's display name, in one place.
 *
 * W47: the product is called mxklab. That is a DISPLAY name only: the analysis
 * engine is still "xkl", and repository, binary, package and storage-key names
 * (including `xkl.theme`) are unchanged. Code that renders the name - the
 * header, later the login card and email text - takes it from here.
 *
 * Two copies cannot: the tab title in app.html and the favicon's aria-label
 * are static text the browser reads before any script runs, and a favicon is
 * rendered outside the document altogether. They are literals, and
 * brand.test.ts fails if either differs from BRAND_NAME, so a rename is this
 * file plus those two, and forgetting one is a red test rather than a tab that
 * disagrees with the page.
 *
 * The wordmark is data rather than markup so the letters and their colours
 * cannot drift apart: each letter names the theme token it is drawn in. The
 * five hues of "xklab" (--title-1 .. --title-5) are matched letter for letter
 * by the favicon, which has to carry them as literal hex (W28), so they stay
 * where they are. The "m" has a hue of its own, --title-0, an orchid between
 * the periwinkle and the rose. It was first drawn in the text ink, and on the
 * sand ground that read as black next to a brown "k", which is the opposite of
 * a rainbow. The favicon keeps its five letters and does not carry the "m".
 */

/** One letter of the wordmark and the theme token it is drawn in. */
export interface WordmarkLetter {
	readonly letter: string;
	/** A custom property defined in every palette in theme.css. */
	readonly token: string;
}

export const BRAND_NAME = 'mxklab';

export const WORDMARK: readonly WordmarkLetter[] = [
	{ letter: 'm', token: '--title-0' },
	{ letter: 'x', token: '--title-1' },
	{ letter: 'k', token: '--title-2' },
	{ letter: 'l', token: '--title-3' },
	{ letter: 'a', token: '--title-4' },
	{ letter: 'b', token: '--title-5' }
];
