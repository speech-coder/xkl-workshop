import { describe, expect, it } from 'vitest';
import { compactMiddle, sourceLabel, sourceOfRef, filterRecordings, MATCH_MODES, noMatchMessage } from './source';

const items = ['lamit/peloso', 'timit/FROM_SCRATCH', 'timit/sa1', 'timit/sa2', 'zebra'].map((id) => ({ id }));
const ids = (r: { id: string }[]) => r.map((i) => i.id);

describe('filterRecordings', () => {
	it('lists everything for an empty pattern, in the given order', () => {
		expect(ids(filterRecordings(items, '', 'contains'))).toEqual(ids(items));
		expect(ids(filterRecordings(items, '   ', 'contains'))).toEqual(ids(items));
	});
	it('contains: anywhere in the name shown, ignoring case', () => {
		expect(ids(filterRecordings(items, 'SA', 'contains'))).toEqual(['timit/sa1', 'timit/sa2']);
		expect(ids(filterRecordings(items, 'scr', 'contains'))).toEqual(['timit/FROM_SCRATCH']);
		expect(ids(filterRecordings(items, 'timit/', 'contains'))).toEqual(['timit/FROM_SCRATCH', 'timit/sa1', 'timit/sa2']);
		expect(ids(filterRecordings(items, 'wav', 'contains'))).toEqual([]); // the extension is not part of the name shown
	});
	it('starts with: the folder counts, since the list shows it', () => {
		expect(ids(filterRecordings(items, 'timit/sa', 'starts'))).toEqual(['timit/sa1', 'timit/sa2']);
		expect(ids(filterRecordings(items, 'timit', 'starts'))).toEqual(['timit/FROM_SCRATCH', 'timit/sa1', 'timit/sa2']);
		expect(ids(filterRecordings(items, 'sa', 'starts'))).toEqual([]);
	});
	it('ends with: the end of the name shown', () => {
		expect(ids(filterRecordings(items, '1', 'ends'))).toEqual(['timit/sa1']);
		expect(ids(filterRecordings(items, 'ZEBRA', 'ends'))).toEqual(['zebra']);
		expect(ids(filterRecordings(items, '.wav', 'ends'))).toEqual([]);
	});
	it('takes no wildcards and no regular expressions: they are letters like the rest', () => {
		expect(ids(filterRecordings(items, 's*', 'contains'))).toEqual([]);
		expect(ids(filterRecordings(items, 'sa.', 'contains'))).toEqual([]);
		expect(ids(filterRecordings(items, '^sa', 'contains'))).toEqual([]);
	});
	it('ignores spaces around the pattern', () => {
		expect(ids(filterRecordings(items, '  zebra ', 'starts'))).toEqual(['zebra']);
	});
});

describe('the modes and the empty message', () => {
	it('lists three modes, contains first', () => {
		expect(MATCH_MODES.map((m) => m.mode)).toEqual(['contains', 'starts', 'ends']);
	});
	it('says what to do when nothing matches', () => {
		expect(noMatchMessage(0, '')).toBe('No recordings here.');
		expect(noMatchMessage(3, 'q')).toBe('No match. Change the pattern.');
	});
});

describe('the source of a reference', () => {
	it('is named after the @, up to the first slash', () => {
		expect(sourceOfRef('@drive/timit/sa1')).toBe('drive');
		expect(sourceOfRef('@corpus-2/x')).toBe('corpus-2');
	});
	it('is the first one ("") for a plain reference, an escaped @@ one, nothing, or a broken one', () => {
		expect(sourceOfRef('timit/sa1')).toBe('');
		expect(sourceOfRef('@@odd/sa1')).toBe('');
		expect(sourceOfRef(null)).toBe('');
		expect(sourceOfRef('')).toBe('');
		expect(sourceOfRef('@')).toBe('');
		expect(sourceOfRef('@/x')).toBe('');
	});
});

describe('sourceLabel', () => {
	it('is the folder, and says when it is not there', () => {
		expect(sourceLabel({ name: '', path: '/data/timit', missing: false })).toBe('/data/timit');
		expect(sourceLabel({ name: 'd', path: '/mnt/d', missing: true })).toBe('/mnt/d (not there now)');
	});
});

describe('compactMiddle', () => {
	const within = (n: number) => (s: string) => s.length <= n;
	const NAME = 'SPEAKER_MGDB/Audio_and_labels/001/MGDB_001_v1';
	it('gives back text that fits, as it is', () => {
		expect(compactMiddle(NAME, within(100))).toBe(NAME);
		expect(compactMiddle(NAME, within(NAME.length))).toBe(NAME);
	});
	it('keeps the start and the end of text that does not, with an ellipsis between, and no more than fits', () => {
		const out = compactMiddle(NAME, within(24));
		expect(out).toHaveLength(24);
		expect(out.startsWith('SPEAKER')).toBe(true);
		expect(out.endsWith('MGDB_001_v1')).toBe(true);
		expect(out).toContain('…');
	});
	it('gives the end the larger share: it is the file name that tells recordings apart', () => {
		const out = compactMiddle(NAME, within(20));
		const [head, tail] = out.split('…');
		expect(tail.length).toBeGreaterThan(head.length);
	});
	it('keeps more as the room grows, one character at a time', () => {
		let last = 0;
		for (let n = 5; n < NAME.length; n++) {
			const out = compactMiddle(NAME, within(n));
			expect(out.length).toBeLessThanOrEqual(n);
			expect(out.length).toBeGreaterThanOrEqual(last);
			last = out.length;
		}
	});
	it('is only the ellipsis when nothing else fits, and never throws on short text', () => {
		expect(compactMiddle(NAME, within(1))).toBe('…');
		expect(compactMiddle(NAME, within(0))).toBe('…');
		expect(compactMiddle('ab', within(1))).toBe('…');
		expect(compactMiddle('', within(0))).toBe('');
	});
});
