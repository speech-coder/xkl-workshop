import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { checkContain, globToRegExp, parentOf, unreadableRules, type CLane } from './contain';

const here = dirname(fileURLToPath(import.meta.url));
interface Case {
	name: string;
	rules: { child: string; parent: string; slack_ms?: number; child_label?: string; parent_label?: string }[];
	lanes: CLane[];
	violations: { rule: number; lane: string; start: number; label: string }[];
}
const cases: Case[] = JSON.parse(readFileSync(join(here, '../../../../api/annotation/testdata/contain-cases.json'), 'utf8'));

describe('containment, on the cases Go runs too', () => {
	it('has the cases', () => expect(cases.length).toBeGreaterThanOrEqual(8));
	for (const c of cases) {
		it(c.name, () => {
			const rules = c.rules.map((r) => ({ slack_ms: 0, child_label: null, parent_label: null, ...r }));
			// the service sends each lane's base; "words 2" is of "words" under the default pattern
			const bases = Object.fromEntries(c.lanes.map((l) => [l.name, l.name.replace(/^(.*) [0-9]+$/, '$1')]));
			const got = checkContain({ bases, contain: rules }, c.lanes).map((v) => ({
				rule: v.rule,
				lane: v.lane,
				start: v.item.start,
				label: v.item.label
			}));
			expect(got).toEqual(c.violations);
		});
	}
});

const glob: { pattern: string; name: string; match: boolean }[] = JSON.parse(
	readFileSync(join(here, '../../../../api/annotation/testdata/glob-cases.json'), 'utf8')
);
describe('lane patterns are Go path.Match, on the cases Go checks against path.Match', () => {
	it('has the cases', () => expect(glob.length).toBeGreaterThanOrEqual(20));
	for (const g of glob) {
		it(`${JSON.stringify(g.pattern)} on ${JSON.stringify(g.name)} is ${g.match}`, () => {
			expect(globToRegExp(g.pattern).test(g.name)).toBe(g.match);
		});
	}
});

const labels: {
	accept: string[];
	reject: string[];
	matches: { pattern: string; input: string; groups: string[] | null }[];
} = JSON.parse(readFileSync(join(here, '../../../../api/annotation/testdata/label-patterns.json'), 'utf8'));
describe('label patterns the service accepts are read here the same way', () => {
	it('every accepted pattern compiles as a JavaScript regular expression (u flag)', () => {
		expect(labels.accept.length).toBeGreaterThanOrEqual(10);
		for (const p of labels.accept) expect(() => new RegExp(p, 'u'), p).not.toThrow();
	});
	it('and matches the same text with the same groups', () => {
		for (const m of labels.matches) {
			const got = new RegExp(m.pattern, 'u').exec(m.input);
			expect(got === null ? null : [...got], `${m.pattern} on ${m.input}`).toEqual(m.groups);
		}
	});
	it('what the service refuses includes what JavaScript reads differently', () => {
		// not a proof that each differs, but these ones do: Go reads them, JavaScript with u does not
		for (const p of ['\\pL', '\\p{Greek}', '\\_', 'a{', 'a}', 'a]', '[\\b]']) {
			expect(labels.reject, p).toContain(p);
		}
		const compile = (p: string) => new RegExp(p, 'u');
		expect(() => compile('\\pL')).toThrow();
		expect(() => compile('\\_')).toThrow();
	});
});

describe('unreadableRules', () => {
	it('names a rule this page cannot run, instead of skipping it in silence', () => {
		const r = (child_label: string | null) => ({ child: 'a', parent: 'b', slack_ms: 0, child_label, parent_label: child_label === null ? null : '$1' });
		expect(unreadableRules({ contain: [r(null), r('^(.)$'), r('\\pL'), r('(')] })).toEqual([2, 3]);
		expect(unreadableRules({})).toEqual([]);
	});
});

describe('the parent of an interval', () => {
	const rules = { bases: {}, contain: [{ child: 'phones', parent: 'words', slack_ms: 0, child_label: null, parent_label: null }] };
	const lanes = [
		{ name: 'words', items: [{ start: 0, end: 1, label: '' }, { start: 1, end: 2, label: 'she' }, { start: 2, end: 3, label: 'had' }] },
		{ name: 'phones', items: [{ start: 1.2, end: 1.5, label: 'sh' }] }
	];
	it('is the labelled interval of the parent lane that holds its middle', () => {
		expect(parentOf(rules, lanes, 'phones', 1.2, 1.5)).toEqual({ lane: 'words', label: 'she', start: 1, end: 2, near: [{ label: 'she', start: 1, end: 2 }, { label: 'had', start: 2, end: 3 }] });
		expect(parentOf(rules, lanes, 'phones', 2.2, 2.5)?.near.map((x) => x.label)).toEqual(['she', 'had']);
	});
	it('is the one it overlaps most when it lies across two', () => {
		expect(parentOf(rules, lanes, 'phones', 1.9, 2.4)?.label).toBe('had');
	});
	it('goes by the label a rule asks for', () => {
		const r = { bases: {}, contain: [{ child: 'phones', parent: 'words', slack_ms: 0, child_label: '^s(h)$', parent_label: 'had' }] };
		expect(parentOf(r, lanes, 'phones', 1.2, 1.5, 'sh')).toBeNull();
		expect(parentOf(r, lanes, 'phones', 2.2, 2.5, 'sh')?.label).toBe('had');
		expect(parentOf(r, lanes, 'phones', 2.2, 2.5, 'x')).toBeNull();
	});
	it('is none for a lane no rule covers, or when nothing holds it', () => {
		expect(parentOf(rules, lanes, 'words', 1.2, 1.5)).toBeNull();
		expect(parentOf(rules, lanes, 'phones', 0.2, 0.5)).toBeNull();
	});
});
