/**
 * Where an `<audio>` element gets its bytes (W51 spike, 2026-11-13).
 *
 * In a browser the element is given the API's URL and streams it. In the desktop shell the
 * page is not served over http: it is served by the shell itself, from a custom scheme
 * (`wails://`), and WebKitGTK refuses media from a custom scheme with "source not supported",
 * even for a plain 200 with the whole body (WebKit bug 146351). `fetch` through the same
 * handler works, and so does a `blob:` URL, so there the bytes are fetched once and handed to
 * the element as one.
 *
 * The rule is "not http or https", not "is Wails": it does not name the shell, and it is the
 * condition the failure is about. (Whether macOS needs it was not tried; it costs one fetch.)
 */
export function needsBlobSource(loc: Pick<Location, 'protocol'> | undefined = globalThis.location): boolean {
	if (!loc) return false;
	return loc.protocol !== 'http:' && loc.protocol !== 'https:';
}

export interface BlobSource {
	/** An object URL for `url`'s bytes. Asking again for the same `url` returns the same one. */
	load(url: string): Promise<string>;
	/** Frees the bytes held. Safe to call at any time, and twice. */
	release(): void;
}

export interface BlobSourceDeps {
	fetch?: typeof fetch;
	createObjectURL?: (b: Blob) => string;
	revokeObjectURL?: (u: string) => void;
}

export function createBlobSource(deps: BlobSourceDeps = {}): BlobSource {
	const doFetch = deps.fetch ?? ((...a: Parameters<typeof fetch>) => fetch(...a));
	const make = deps.createObjectURL ?? ((b: Blob) => URL.createObjectURL(b));
	const revoke = deps.revokeObjectURL ?? ((u: string) => URL.revokeObjectURL(u));

	let held: { url: string; object: Promise<string> } | null = null;

	function drop() {
		const h = held;
		held = null;
		// A load still in flight revokes its URL as soon as it has one.
		if (h) void h.object.then(revoke, () => {});
	}

	return {
		load(url) {
			if (held && held.url === url) return held.object;
			drop();
			const object = (async () => {
				const res = await doFetch(url);
				if (!res.ok) throw new Error(`the audio could not be loaded (${res.status})`);
				return make(await res.blob());
			})();
			const mine = { url, object };
			held = mine;
			// A failure must not be remembered: the next try fetches again.
			object.catch(() => {
				if (held === mine) held = null;
			});
			return object;
		},
		release: drop
	};
}
