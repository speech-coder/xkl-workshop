import { describe, expect, it } from 'vitest';
import { createHash } from 'node:crypto';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import * as fontkit from 'fontkit';
import { canvasFont, onFontsLoaded } from './fonts';

const HERE = dirname(fileURLToPath(import.meta.url));
const FONTS = join(HERE, '..', '..', '..', 'static', 'fonts');
const css = readFileSync(join(HERE, 'fonts.css'), 'utf8');
const notice = readFileSync(join(FONTS, 'NOTICE.md'), 'utf8');

/** family -> the files its @font-face rules point at */
function faces(): Map<string, string[]> {
	const out = new Map<string, string[]>();
	for (const m of css.matchAll(/@font-face\s*\{([^}]*)\}/g)) {
		const family = /font-family:\s*'([^']+)'/.exec(m[1])![1];
		const file = /url\('\/fonts\/([^']+)'\)/.exec(m[1])![1];
		out.set(family, [...(out.get(family) ?? []), file]);
	}
	return out;
}

/** The families in a --font-* token, in order. */
function stack(token: string): string[] {
	const m = new RegExp(`${token}:\\s*([^;]+);`).exec(css)!;
	return m[1].split(',').map((f) => f.trim().replace(/^'|'$/g, ''));
}

// What phonetic transcription needs: the IPA chart's letters, its diacritics and suprasegmentals.
const IPA_LETTERS = 'pbtdʈɖcɟkɡqɢʔmɱnɳɲŋɴʙrʀⱱɾɽɸβfvθðszʃʒʂʐçʝxɣχʁħʕhɦɬɮʋɹɻjɰlɭʎʟɓɗʄɠʛʘǀǃǂǁɺɧʍwɥʜʢʡɕʑɫiyɨʉɯuɪʏʊeøɘɵɤoəɛœɜɞʌɔæɐaɶɑɒ';
const IPA_MARKS = 'ʰʷʲˠˤⁿˡ˞ˈˌːˑ˥˦˧˨˩↗↘‖‿|.';
const IPA_COMBINING = [
	0x325, 0x32c, 0x339, 0x31c, 0x31f, 0x320, 0x308, 0x33d, 0x329, 0x32f, 0x324, 0x330, 0x33c, 0x334, 0x31d, 0x31e,
	0x318, 0x319, 0x32a, 0x33a, 0x33b, 0x303, 0x31a, 0x306, 0x361, 0x35c, 0x301, 0x300, 0x302, 0x30c, 0x304, 0x30b, 0x30f
];
const IPA = [...IPA_LETTERS, ...IPA_MARKS].map((c) => c.codePointAt(0)!).concat(IPA_COMBINING);

function opens(file: string) {
	const f = fontkit.openSync(join(FONTS, file));
	return 'fonts' in f ? f.fonts[0] : f;
}

describe('the bundled font files', () => {
	const files = readdirSync(FONTS).filter((f) => f.endsWith('.woff2'));

	it('are the unmodified upstream files: each matches the checksum in NOTICE.md', () => {
		expect(files.length).toBeGreaterThan(0);
		for (const file of files) {
			const sum = createHash('sha256').update(readFileSync(join(FONTS, file))).digest('hex');
			expect(notice, `${file} is not as recorded in NOTICE.md (replaced, or re-subset?)`).toContain(`${sum}  ${file}`);
		}
	});

	it('are each used by an @font-face, and each @font-face file exists', () => {
		const used = [...faces().values()].flat();
		expect(used.sort()).toEqual([...files].sort());
		for (const f of used) expect(existsSync(join(FONTS, f))).toBe(true);
	});

	it('travel with the licence of each family', () => {
		for (const lic of ['IBM-Plex-OFL.txt', 'Charis-SIL-OFL.txt', 'Lilex-OFL.txt']) {
			const text = readFileSync(join(FONTS, 'licenses', lic), 'utf8');
			expect(text).toContain('SIL OPEN FONT LICENSE Version 1.1');
		}
	});
});

describe('IPA', () => {
	it('knows what it is checking for', () => {
		// A broken scan would let every check below pass.
		expect(IPA.length).toBeGreaterThan(150);
	});

	it('is covered by the annotation font itself', () => {
		const font = opens(faces().get(stack('--font-annotation')[0])![0]);
		const missing = IPA.filter((cp) => !font.hasGlyphForCodePoint(cp)).map((cp) => cp.toString(16));
		expect(missing).toEqual([]);
	});

	it.each(['--font-ui', '--font-code', '--font-annotation'])(
		'%s: every IPA symbol is in at least one bundled font of its stack, so none is left to the system',
		(token) => {
			const bundled = faces();
			const fonts = stack(token)
				.filter((family) => bundled.has(family))
				.map((family) => opens(bundled.get(family)![0]));
			const missing = IPA.filter((cp) => !fonts.some((f) => f.hasGlyphForCodePoint(cp))).map((cp) => cp.toString(16));
			expect(missing).toEqual([]);
		}
	);

	it('the UI and code fonts alone do not cover it: the fallback is doing real work (the control)', () => {
		const ui = opens('IBMPlexSans-Regular.woff2');
		const code = opens('Lilex-Regular.woff2');
		const gone = IPA.filter((cp) => !ui.hasGlyphForCodePoint(cp) && !code.hasGlyphForCodePoint(cp));
		expect(gone.length).toBeGreaterThan(100);
	});

	it('keeps a and ɑ apart in the annotation font', () => {
		const font = opens('Charis-Regular.woff2');
		const a = font.glyphForCodePoint(0x61);
		const alpha = font.glyphForCodePoint(0x251);
		expect(a.id).not.toBe(alpha.id);
		expect(a.path.toSVG()).not.toBe(alpha.path.toSVG());
	});
});

describe('the roles', () => {
	it('lead with the right family', () => {
		expect(stack('--font-ui')[0]).toBe('IBM Plex Sans');
		expect(stack('--font-code')[0]).toBe('Lilex');
		expect(stack('--font-annotation')[0]).toBe('Charis SIL');
	});
	it('end in a generic family, for the moment before a face has loaded', () => {
		for (const t of ['--font-ui', '--font-code', '--font-annotation']) {
			expect(['sans-serif', 'monospace', 'serif']).toContain(stack(t).at(-1));
		}
	});
});

describe('canvasFont', () => {
	const style = (v: Record<string, string>) => ({ getPropertyValue: (k: string) => v[k] ?? '' });
	it('builds the string from the token, at the size asked for', () => {
		expect(canvasFont(style({ '--font-ui': " 'IBM Plex Sans', sans-serif " }), '10px', 'ui')).toBe("10px 'IBM Plex Sans', sans-serif");
		expect(canvasFont(style({ '--font-annotation': "'Charis SIL', serif" }), '11px', 'annotation')).toBe("11px 'Charis SIL', serif");
	});
	it('falls back to a generic stack when the token is missing', () => {
		expect(canvasFont(style({}), '10px', 'ui')).toBe('10px system-ui, sans-serif');
		expect(canvasFont(style({}), '10px', 'annotation')).toBe('10px serif');
	});
	it('no canvas lane sets a font by hand any more', () => {
		const dir = join(HERE, '..', 'components');
		for (const f of readdirSync(dir).filter((x) => x.endsWith('Lane.svelte'))) {
			expect(readFileSync(join(dir, f), 'utf8'), f).not.toMatch(/\.font\s*=\s*['"`]/);
		}
	});
});

describe('onFontsLoaded', () => {
	it('listens for loadingdone, and stops when told', () => {
		const added: string[] = [];
		const removed: string[] = [];
		let cb: (() => void) | undefined;
		const fake = {
			addEventListener: (t: string, f: () => void) => { added.push(t); cb = f; },
			removeEventListener: (t: string, f: () => void) => { if (f === cb) removed.push(t); }
		} as unknown as FontFaceSet;
		let n = 0;
		const stop = onFontsLoaded(() => n++, fake);
		cb!();
		cb!();
		expect(n).toBe(2);
		stop();
		expect([added, removed]).toEqual([['loadingdone'], ['loadingdone']]);
	});
	it('does nothing where there is no font set', () => {
		expect(() => onFontsLoaded(() => {}, undefined)()).not.toThrow();
	});
});
