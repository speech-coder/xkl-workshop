/**
 * Hand a file to the person, wherever the page runs.
 *
 * In a browser it is a download: a Blob with the file's own type, offered through a link with a `download` name. The desktop window is
 * not a browser (its web view starts no download from a link), so the shell has a route that takes the bytes and opens the operating
 * system's own Save dialog (`/__shell/save`, desktop/save.go). The page asks the shell first; a page with no shell behind it gets no
 * answer it recognises and downloads instead, so the same call works in both and nothing here says which one it is.
 */

export type SaveResult =
	| { how: 'shell'; path: string }
	| { how: 'cancelled' }
	| { how: 'download'; name: string };

/** The shell took the file and could not save it: the reason is its own words. */
export class SaveFailed extends Error {}

export interface SaveDeps {
	fetch: typeof fetch;
	/** Offer a blob as a download under a name. */
	download: (blob: Blob, name: string) => void;
}

function browserDownload(blob: Blob, name: string): void {
	const url = URL.createObjectURL(blob);
	const a = document.createElement('a');
	a.href = url;
	a.download = name;
	a.rel = 'noopener';
	a.style.display = 'none';
	document.body.appendChild(a);
	a.click();
	a.remove();
	// after the browser has had the click: revoking at once can cancel the download
	setTimeout(() => URL.revokeObjectURL(url), 30_000);
}

/** `folder` is where the Save dialog starts (the shell uses it only if it is a folder that is there). `data` is the text of the file, or the parts of one that is not text (a take's WAV: the header, then its chunks). */
export async function saveFile(name: string, mime: string, data: string | BlobPart[], deps: Partial<SaveDeps> = {}, folder = ''): Promise<SaveResult> {
	const doFetch = deps.fetch ?? fetch;
	const download = deps.download ?? browserDownload;
	const blob = new Blob(typeof data === 'string' ? [data] : data, { type: mime });

	try {
		const r = await doFetch(`/__shell/save?name=${encodeURIComponent(name)}${folder ? `&dir=${encodeURIComponent(folder)}` : ''}`, { method: 'POST', headers: { 'Content-Type': mime }, body: blob });
		if (r.status === 204) return { how: 'cancelled' };
		// The shell marks its answers: a failure of its own (a full disk, a dialog that failed) is the shell's to report, and a download would
		// not save to the place chosen, or at all, in its web view. Any other failure is a page with no shell behind it.
		if (!r.ok && r.headers.get('X-XKL-Shell')) throw new SaveFailed((await r.text()).trim() || `the shell answered ${r.status}`);
		if (r.ok && (r.headers.get('content-type') ?? '').includes('application/json')) {
			const body = (await r.json()) as { saved?: unknown };
			if (typeof body.saved === 'string') return { how: 'shell', path: body.saved };
		}
	} catch (e) {
		if (e instanceof SaveFailed) throw e;
		// no shell behind the page: a browser
	}
	download(blob, name);
	return { how: 'download', name };
}
