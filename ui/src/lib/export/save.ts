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

export async function saveFile(name: string, mime: string, text: string, deps: Partial<SaveDeps> = {}): Promise<SaveResult> {
	const doFetch = deps.fetch ?? fetch;
	const download = deps.download ?? browserDownload;
	const blob = new Blob([text], { type: mime });

	try {
		const r = await doFetch(`/__shell/save?name=${encodeURIComponent(name)}`, { method: 'POST', headers: { 'Content-Type': mime }, body: blob });
		if (r.status === 204) return { how: 'cancelled' };
		if (r.ok && (r.headers.get('content-type') ?? '').includes('application/json')) {
			const body = (await r.json()) as { saved?: unknown };
			if (typeof body.saved === 'string') return { how: 'shell', path: body.saved };
		}
	} catch {
		// no shell behind the page: a browser
	}
	download(blob, name);
	return { how: 'download', name };
}
