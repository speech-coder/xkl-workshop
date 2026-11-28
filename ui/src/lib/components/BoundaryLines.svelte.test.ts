// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it } from 'vitest';
import BoundaryLines from './BoundaryLines.svelte';
import TierLane from './TierLane.svelte';
import { BOUNDARY_LINES_DEFAULTS } from '../tiers/focuslines';
import type { TimelineState } from '../timeline/timeline';

let mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
	mounted.forEach((m) => unmount(m));
	mounted = [];
	document.body.innerHTML = '';
});
const timeline: TimelineState = { sampleRate: 16000, totalSamples: 160000, viewStartSample: 0, samplesPerPixel: 10 };
const lines = (props: Record<string, unknown>) => {
	mounted.push(mount(BoundaryLines, { target: document.body, props: { timeline, width: 400, setting: BOUNDARY_LINES_DEFAULTS, samples: [1000, 2000], ...props } }));
	flushSync();
	return [...document.querySelectorAll<HTMLElement>('.line')];
};

describe('the boundary lines over the signal', () => {
	it('are one per boundary, at the x the timeline gives', () => {
		expect(lines({}).map((l) => l.style.left)).toEqual(['100px', '200px']);
	});
	it('are not there for no lane, or when the setting turns them off', () => {
		expect(lines({ samples: [] })).toHaveLength(0);
		document.body.innerHTML = '';
		expect(lines({ setting: { ...BOUNDARY_LINES_DEFAULTS, enabled: false } })).toHaveLength(0);
	});
	it('draw the one at the cursor stronger, with the settings\' opacities', () => {
		const l = lines({ nearSample: 1003 });
		expect(l[0].querySelector('i')!.style.opacity).toBe(String(BOUNDARY_LINES_DEFAULTS.alphaNear));
		expect(l[1].querySelector('i')!.style.opacity).toBe(String(BOUNDARY_LINES_DEFAULTS.alpha));
	});
});

describe('the name of a lane in View mode', () => {
	const lane = (extra: Record<string, unknown>) => {
		mounted.push(mount(TierLane, { target: document.body, props: { name: 'phone', intervals: [], timeline, ...extra } }));
		flushSync();
	};
	it('is a button that chooses the lane, pressed when it is chosen', () => {
		let clicks = 0;
		lane({ onChoose: () => clicks++, chosen: true });
		const b = document.querySelector<HTMLButtonElement>('button.view-choose')!;
		expect(b.getAttribute('aria-pressed')).toBe('true');
		expect(document.querySelector('.tier.chosen')).not.toBeNull();
		b.click();
		expect(clicks).toBe(1);
	});
	it('is plain text with no choosing handler, and the lane is not marked chosen in Edit mode', () => {
		lane({ chosen: true, editState: 'editing' });
		expect(document.querySelector('button.view-choose')).toBeNull();
		expect(document.querySelector('.tier.chosen')).toBeNull();
	});
});
