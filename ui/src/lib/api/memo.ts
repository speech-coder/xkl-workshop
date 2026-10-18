/**
 * A small least-recently-used memory of answers, by key.
 *
 * It holds the *promise*, so two askers of the same thing at once share one request, and one that fails is
 * forgotten (a refusal such as "the window runs off the signal" is an answer for that moment, never for ever).
 * Bounded by the number of entries: oldest unused goes first.
 *
 * What it must never be is a source of wrong answers, so what goes in the key is everything the answer depends
 * on, and the owner of a memo decides that (see `spectralSlice`). The answers are shared, not copied: a caller
 * must not change one.
 */
export class Memo<T> {
	private entries = new Map<string, Promise<T>>();

	constructor(private readonly max: number) {
		if (!Number.isInteger(max) || max < 1) throw new Error('a memo holds at least one answer');
	}

	get size(): number {
		return this.entries.size;
	}

	/** The answer for `key`, asking `make` only if there is none (or the last ask failed). */
	get(key: string, make: () => Promise<T>): Promise<T> {
		const held = this.entries.get(key);
		if (held) {
			// Most recently used goes to the end.
			this.entries.delete(key);
			this.entries.set(key, held);
			return held;
		}
		const asked = make();
		this.entries.set(key, asked);
		asked.catch(() => {
			// Only if it is still this ask that is held: a later one under the same key stays.
			if (this.entries.get(key) === asked) this.entries.delete(key);
		});
		while (this.entries.size > this.max) {
			const oldest = this.entries.keys().next().value as string;
			this.entries.delete(oldest);
		}
		return asked;
	}

	clear(): void {
		this.entries.clear();
	}
}
