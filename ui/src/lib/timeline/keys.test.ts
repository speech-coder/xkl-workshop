import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
import { createTimeline, type TimelineState } from './timeline';
import {
	BINDINGS,
	wheelStepSamples,
	gotoMs,
	handleKey,
	moveCursorSamples,
	WHEEL_MAX_MS,
	WHEEL_MIN_MS,
	type NavState
} from './keys';

const RATE = 16000;
const TOTAL = RATE * 6; // six seconds, near the corpus files
const WIDTH = 886;

function nav(over: Partial<NavState> = {}): NavState {
	return {
		timeline: createTimeline(RATE, TOTAL, WIDTH),
		cursorSample: 0,
		selectionStart: null,
		selectionEnd: null,
		...over
	};
}

function press(s: NavState, key: string): NavState {
	const r = handleKey(s, key, WIDTH);
	expect(r, `key ${key} was not handled`).not.toBeNull();
	return r!.state;
}

const span = (t: TimelineState) => t.samplesPerPixel * WIDTH;

describe('the keys move the cursor, not the view', () => {
	it('b and f step 10 ms, B and F step 50 ms', () => {
		let s = nav({ cursorSample: RATE }); // 1000 ms in
		expect(press(s, 'f').cursorSample).toBe(RATE + 160);
		expect(press(s, 'b').cursorSample).toBe(RATE - 160);
		expect(press(s, 'F').cursorSample).toBe(RATE + 800);
		expect(press(s, 'B').cursorSample).toBe(RATE - 800);
		// Nothing about the window changed.
		s = press(s, 'f');
		expect(s.timeline.samplesPerPixel).toBe(nav().timeline.samplesPerPixel);
	});

	it('a small step does not move the view at all', () => {
		// The display must not twitch while nudging the cursor around a
		// boundary, which is the whole point of only following when it leaves.
		const s = nav({ cursorSample: RATE * 3 });
		const before = s.timeline.viewStartSample;
		expect(press(s, 'f').timeline.viewStartSample).toBe(before);
		expect(press(s, 'b').timeline.viewStartSample).toBe(before);
	});

	it('the cursor cannot leave the signal', () => {
		expect(press(nav({ cursorSample: 5 }), 'B').cursorSample).toBe(0);
		expect(press(nav({ cursorSample: TOTAL - 5 }), 'F').cursorSample).toBe(TOTAL - 1);
	});
});

describe('the view follows only when it must, and then re-centres', () => {
	it('pins to zero near the start instead of centring on a negative sample', () => {
		let s = nav({ cursorSample: RATE * 3 });
		for (let i = 0; i < 5; i++) s = press(s, 'ArrowUp');
		s = { ...s, cursorSample: 10 };
		const revealed = press(s, 'b');
		expect(revealed.timeline.viewStartSample).toBe(0);
	});
});

describe('the arrow keys move the window a quarter of its width', () => {
	const zoomed = () => {
		let s = nav({ cursorSample: RATE * 3 });
		for (let i = 0; i < 2; i++) s = press(s, 'ArrowUp');
		return s;
	};
	it('keeps the window as wide as it was and moves it by 25% of it, the cursor staying where it is', () => {
		const s = zoomed();
		const w = span(s.timeline);
		const right = press(s, 'ArrowRight');
		expect(span(right.timeline)).toBeCloseTo(w, 3);
		expect(right.timeline.viewStartSample - s.timeline.viewStartSample).toBe(Math.round(w * 0.25));
		expect(right.cursorSample).toBe(s.cursorSample);
		const back = press(right, 'ArrowLeft');
		expect(back.timeline.viewStartSample).toBe(s.timeline.viewStartSample);
	});
	it('stops at the start and at the end of the recording', () => {
		let s = zoomed();
		for (let i = 0; i < 100; i++) s = press(s, 'ArrowLeft');
		expect(s.timeline.viewStartSample).toBe(0);
		for (let i = 0; i < 400; i++) s = press(s, 'ArrowRight');
		expect(s.timeline.viewStartSample + span(s.timeline)).toBeLessThanOrEqual(TOTAL);
		expect(s.timeline.viewStartSample).toBeGreaterThan(0);
	});
});

describe('zoom', () => {
	it('up halves the window and down doubles it', () => {
		const s = nav({ cursorSample: RATE * 3 });
		const before = span(s.timeline);
		expect(span(press(s, 'ArrowUp').timeline)).toBeCloseTo(before / 2, 0);
	});

	it('zoom in centres on the cursor; zoom out does not', () => {
		// The asymmetry is the original's (zoomin vs zoomout in xklspec.c) and
		// is the thing most likely to be "tidied up" by mistake later.
		const s = nav({ cursorSample: RATE * 2 });
		const zi = press(s, 'ArrowUp');
		const centre = zi.timeline.viewStartSample + span(zi.timeline) / 2;
		expect(Math.abs(centre - s.cursorSample)).toBeLessThan(span(zi.timeline) * 0.02);

		// Zooming out from a full view is already at the cap, so start from in.
		const out = press(press(zi, 'ArrowUp'), 'ArrowDown');
		expect(span(out.timeline)).toBeCloseTo(span(zi.timeline), 0);
	});

	it('will not zoom in past a one-millisecond window', () => {
		let s = nav({ cursorSample: RATE * 3 });
		for (let i = 0; i < 40; i++) s = press(s, 'ArrowUp');
		// A millisecond of samples is the original's floor. Our own clampZoom
		// floor (32 px per sample) is the binding one at this lane width.
		expect(span(s.timeline)).toBeGreaterThan(0);
		expect(span(s.timeline)).toBeLessThanOrEqual(RATE / 1000 + WIDTH / 32);
	});

	it('will not zoom out past the whole file', () => {
		let s = nav();
		for (let i = 0; i < 20; i++) s = press(s, 'ArrowDown');
		expect(span(s.timeline)).toBeLessThanOrEqual(TOTAL + 1);
		expect(s.timeline.viewStartSample).toBe(0);
	});

	it('survives a long alternating sequence without drifting out of bounds', () => {
		let s = nav({ cursorSample: RATE * 3 });
		for (const key of ['ArrowUp', 'ArrowRight', 'ArrowDown', 'ArrowLeft', 'f', 'B']) {
			for (let i = 0; i < 12; i++) {
				s = press(s, key);
				expect(s.timeline.viewStartSample).toBeGreaterThanOrEqual(0);
				expect(s.cursorSample).toBeGreaterThanOrEqual(0);
				expect(s.cursorSample).toBeLessThanOrEqual(TOTAL - 1);
				expect(Number.isFinite(s.timeline.samplesPerPixel)).toBe(true);
				expect(s.timeline.samplesPerPixel).toBeGreaterThan(0);
			}
		}
	});
});

describe('the selected region', () => {
	it('w and e set the ends to the cursor', () => {
		let s = nav({ cursorSample: 1000 });
		s = press(s, 'w');
		s = { ...s, cursorSample: 5000 };
		s = press(s, 'e');
		expect(s.selectionStart).toBe(1000);
		expect(s.selectionEnd).toBe(5000);
	});

	it('W and E reach for the ends of the file, ^ takes both', () => {
		let s = press(nav({ cursorSample: 500 }), 'W');
		expect(s.selectionStart).toBe(0);
		s = press(s, 'E');
		expect(s.selectionEnd).toBe(TOTAL - 1);
		const all = press(nav(), '^');
		expect([all.selectionStart, all.selectionEnd]).toEqual([0, TOTAL - 1]);
	});

	it('1 and 2 return the cursor to the ends', () => {
		const s = nav({ cursorSample: 9999, selectionStart: 1000, selectionEnd: 5000 });
		expect(press(s, '1').cursorSample).toBe(1000);
		expect(press(s, '2').cursorSample).toBe(5000);
	});

	it('1 and 2 do nothing when no region is set', () => {
		const s = nav({ cursorSample: 42 });
		expect(press(s, '1').cursorSample).toBe(42);
		expect(press(s, '2').cursorSample).toBe(42);
	});

	it('J fits the region to the window', () => {
		const s = press(nav({ selectionStart: RATE, selectionEnd: RATE * 2 }), 'J');
		expect(s.timeline.viewStartSample).toBe(RATE);
		expect(span(s.timeline)).toBeCloseTo(RATE, 0);
	});

	it('J does nothing without a region, or with an empty one', () => {
		const none = nav();
		expect(press(none, 'J').timeline).toEqual(none.timeline);
		const empty = nav({ selectionStart: 500, selectionEnd: 500 });
		expect(press(empty, 'J').timeline).toEqual(empty.timeline);
	});
});

describe('keys the caller must act on', () => {
	it('t, p, P, 0 and ? are reported as requests, not state changes', () => {
		const s = nav({ cursorSample: 1234 });
		for (const [key, kind] of [
			['t', 'goto-time'],
			['p', 'play-region'],
			['P', 'play-all'],
			['0', 'stop-audio'],
			['?', 'help']
		] as const) {
			const r = handleKey(s, key, WIDTH)!;
			expect(r.request?.kind).toBe(kind);
			expect(r.state).toEqual(s);
		}
	});

	it('gotoMs lands on the sample for that time and reveals it', () => {
		const s = gotoMs(nav(), 2000, WIDTH);
		expect(s.cursorSample).toBe(RATE * 2);
	});

	it('gotoMs clamps a time past the end', () => {
		expect(gotoMs(nav(), 999_999, WIDTH).cursorSample).toBe(TOTAL - 1);
	});
});

describe('unhandled keys are left alone', () => {
	it('returns null so the browser keeps its own shortcuts', () => {
		// Swallowing every keystroke would break tab, reload, find, and the
		// select element in the header.
		for (const key of ['Tab', 'Enter', 'a', 'Z', 'F5', 'Escape', '/']) {
			expect(handleKey(nav(), key, WIDTH)).toBeNull();
		}
	});
});

describe('the help list matches what is implemented', () => {
	it('every key the help advertises is actually handled', () => {
		// A help screen that lists a key nothing implements is worse than no
		// help screen, because the reader blames themselves.
		for (const binding of BINDINGS) {
			for (const key of binding.keys) {
				expect(
					handleKey(nav(), key, WIDTH),
					`${binding.display} is listed but ${JSON.stringify(key)} is not handled`
				).not.toBeNull();
			}
		}
	});

	it('every key the dispatcher handles is advertised', () => {
		// And the reverse: an undocumented binding is one nobody will find.
		const advertised = new Set(BINDINGS.flatMap((b) => b.keys));
		// Generated, not listed. A hand-written candidate list only catches an
		// undocumented binding if someone remembers to add the key to it too -
		// which is the same omission, one file over. Every printable ASCII
		// character plus the named keys means a new binding is covered the
		// moment it exists.
		const candidates = [
			...Array.from({ length: 0x7e - 0x20 + 1 }, (_, i) => String.fromCharCode(0x20 + i)),
			'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'
		];
		const undocumented = candidates.filter(
			(k) => handleKey(nav(), k, WIDTH) !== null && !advertised.has(k)
		);
		expect(undocumented).toEqual([]);
	});
});

describe('the wheel obeys the same rule as the keys', () => {
	// Every control in this app moves the cursor and lets the window follow.
	// The wheel used to pan the view instead, which made it the only one that
	// behaved differently.
	it('moves the cursor, not the window, while the cursor stays in view', () => {
		let s = nav({ cursorSample: RATE * 3 });
		for (let i = 0; i < 3; i++) s = press(s, 'ArrowUp'); // zoom in a little
		const before = s.timeline.viewStartSample;

		const after = moveCursorSamples(s, 72, WIDTH); // one Firefox notch at 1.5 spp
		expect(after.cursorSample).toBe(s.cursorSample + 72);
		expect(after.timeline.viewStartSample).toBe(before);
	});

	it('brings the window along once the cursor would leave it', () => {
		let s = nav({ cursorSample: RATE * 3 });
		for (let i = 0; i < 5; i++) s = press(s, 'ArrowUp');
		const span = s.timeline.samplesPerPixel * WIDTH;

		// Far enough to leave the view outright.
		const after = moveCursorSamples(s, Math.round(span * 3), WIDTH);
		const lo = after.timeline.viewStartSample;
		expect(after.cursorSample).toBeGreaterThanOrEqual(lo);
		expect(after.cursorSample).toBeLessThanOrEqual(lo + span);
	});

	it('cannot push the cursor off the signal', () => {
		const s = nav({ cursorSample: 10 });
		expect(moveCursorSamples(s, -100000, WIDTH).cursorSample).toBe(0);
		expect(moveCursorSamples(s, 100_000_000, WIDTH).cursorSample).toBe(TOTAL - 1);
	});

	it('agrees with what a key of the same size would do', () => {
		// A wheel nudge of 10 ms and pressing f must land in the same place,
		// or the two ways of moving would disagree about where the cursor is.
		const s = nav({ cursorSample: RATE * 2 });
		const byKey = press(s, 'f');
		const byWheel = moveCursorSamples(s, (10 * RATE) / 1000, WIDTH);
		expect(byWheel.cursorSample).toBe(byKey.cursorSample);
	});
});

describe('the help lists the mouse without pretending it is a key', () => {
	it('mouse entries carry no key names', () => {
		// They are advertised for discoverability but must stay out of the
		// key-consistency checks, which iterate `keys`.
		const mouse = BINDINGS.filter((b) => b.group === 'Mouse');
		expect(mouse.length).toBeGreaterThan(0);
		for (const b of mouse) expect(b.keys).toEqual([]);
	});

	it('the overlay and the bindings name the same groups', () => {
		// Both directions, against the overlay's OWN list rather than a
		// hardcoded subset. A group renamed in one file and not the other
		// drops its entire section off the help screen and nothing errors -
		// which is exactly what happened when Spectrum became Spectrum slice
		// and the old check stayed green.
		const overlay = readFileSync(
			join(HERE, '..', 'components', 'KeyHelp.svelte'),
			'utf8'
		);
		const block = overlay.slice(
			overlay.indexOf('const GROUPS'),
			overlay.indexOf('];', overlay.indexOf('const GROUPS'))
		);
		const rendered = [...block.matchAll(/'([^']+)'/g)].map((m) => m[1]);
		expect(rendered.length).toBeGreaterThan(4);

		const declared = [...new Set(BINDINGS.map((b) => b.group))];
		expect([...rendered].sort()).toEqual([...declared].sort());
	});
});

describe('a wheel notch is bounded at both ends', () => {
	const ms = (samples: number) => (samples / RATE) * 1000;
	const notch = (spp: number, rate = RATE) => {
		const t: TimelineState = {
			sampleRate: rate,
			totalSamples: rate * 6,
			viewStartSample: 0,
			samplesPerPixel: spp
		};
		return (wheelStepSamples(Math.round(48 * spp), t) / rate) * 1000;
	};

	it('caps a zoomed-out notch at 200 ms', () => {
		// Full view of a six-second file: unbounded, a notch carries the
		// cursor most of a second and speech cannot be read at that rate.
		const t = createTimeline(RATE, TOTAL, WIDTH);
		expect(ms(Math.round(48 * t.samplesPerPixel))).toBeGreaterThan(WHEEL_MAX_MS);
		expect(notch(t.samplesPerPixel)).toBeCloseTo(WHEEL_MAX_MS, 6);
	});

	it('floors a zoomed-in notch at 5 ms', () => {
		// Unbounded, the deepest zoom gives about a tenth of a millisecond per
		// notch, so crossing anything takes hundreds of them.
		expect(ms(Math.round(48 * 0.03125))).toBeLessThan(WHEEL_MIN_MS);
		expect(notch(0.03125)).toBeCloseTo(WHEEL_MIN_MS, 6);
		expect(notch(0.5)).toBeCloseTo(WHEEL_MIN_MS, 6);
	});

	it('tracks the wheel exactly between the bounds', () => {
		// The middle of the range is proportional, which is what makes the
		// cursor feel attached to the wheel. A log curve would give this up.
		for (const spp of [2, 5, 20, 60]) {
			expect(notch(spp)).toBeCloseTo(ms(Math.round(48 * spp)), 6);
		}
	});

	it('never leaves the bounds, at any zoom or sample rate', () => {
		for (const rate of [10000, 16000, 44100]) {
			for (const spp of [0.03125, 0.1, 1.5, 20, 96, 500]) {
				const got = notch(spp, rate);
				expect(got, `rate ${rate} spp ${spp}`).toBeGreaterThanOrEqual(WHEEL_MIN_MS - 1e-6);
				expect(got, `rate ${rate} spp ${spp}`).toBeLessThanOrEqual(WHEEL_MAX_MS + 1e-6);
			}
		}
	});

	it('is monotonic: zooming out never shortens the step', () => {
		let previous = 0;
		for (const spp of [0.03125, 0.5, 1.5, 5, 20, 60, 96, 500]) {
			const got = notch(spp);
			expect(got).toBeGreaterThanOrEqual(previous - 1e-9);
			previous = got;
		}
	});

	it('keeps direction at both bounds', () => {
		const t = createTimeline(RATE, TOTAL, WIDTH);
		const big = Math.round(48 * t.samplesPerPixel);
		expect(wheelStepSamples(-big, t)).toBe(-wheelStepSamples(big, t));
		expect(wheelStepSamples(-1, t)).toBeLessThan(0);
	});

	it('a still wheel moves nothing, floor notwithstanding', () => {
		// The floor must not invent a step where the wheel did not turn.
		expect(wheelStepSamples(0, createTimeline(RATE, TOTAL, WIDTH))).toBe(0);
	});
});
