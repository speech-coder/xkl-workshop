// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { TimelineState } from '../timeline/timeline';

const spectrogram = vi.fn();
vi.mock('../api/client', async (orig) => ({ ...(await orig<typeof import('../api/client')>()), spectrogram: (...a: unknown[]) => spectrogram(...a) }));
const { default: SpectrogramLane } = await import('./SpectrogramLane.svelte');

const timeline: TimelineState = { sampleRate: 16000, totalSamples: 160000, viewStartSample: 0, samplesPerPixel: 160 };
const reply = { layer_id: 'g', frames: 1, channels: 1, hop_samples: 160, window_samples: 400, t0: [0], values: [-300], sampleRate: 16000 };

afterEach(() => {
	vi.useRealTimers();
	spectrogram.mockReset();
	document.body.innerHTML = '';
});

describe('the spectrogram lane and the tip over the signal (W137)', () => {
	it('says it has nothing to read when it goes away, so a hidden lane leaves no cells behind', () => {
		const onGram = vi.fn();
		const lane = mount(SpectrogramLane, { target: document.body, props: { item: null, timeline, width: 0, onGram } });
		flushSync();
		expect(onGram).not.toHaveBeenCalled();
		unmount(lane);
		expect(onGram).toHaveBeenCalledWith(null, null);
	});

	it('after a failed request, coming back to the view drawn before asks for it again and publishes its cells (Copilot, #200)', async () => {
		vi.useFakeTimers();
		const onGram = vi.fn();
		const props = $state({ item: 'r.wav', timeline, width: 100, onGram });
		const settle = async () => {
			flushSync();
			await vi.advanceTimersByTimeAsync(200);
			flushSync();
		};
		const lane = mount(SpectrogramLane, { target: document.body, props });
		spectrogram.mockResolvedValueOnce(reply);
		await settle();
		expect(onGram).toHaveBeenLastCalledWith('r.wav', reply);

		spectrogram.mockRejectedValueOnce(new Error('503'));
		props.timeline = { ...timeline, viewStartSample: 50000 };
		await settle();
		expect(onGram).toHaveBeenLastCalledWith(null, null);

		spectrogram.mockResolvedValueOnce(reply);
		props.timeline = timeline;
		await settle();
		expect(spectrogram).toHaveBeenCalledTimes(3);
		expect(onGram).toHaveBeenLastCalledWith('r.wav', reply);
		unmount(lane);
	});
});
