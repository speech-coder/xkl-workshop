/**
 * Ask the person for a folder, where the page has a shell behind it: the desktop's route opens the operating system's own folder dialog
 * (`/__shell/folder`, desktop/save.go). A browser has no such route, and there the answer is `none`, so the page can say that adding a
 * folder is for the desktop and not pretend.
 */

export type FolderResult = { how: 'shell'; path: string } | { how: 'cancelled' } | { how: 'none' } | { how: 'failed'; message: string };

export async function pickFolder(doFetch: typeof fetch = fetch): Promise<FolderResult> {
	try {
		const r = await doFetch('/__shell/folder', { method: 'POST' });
		if (r.status === 204) return { how: 'cancelled' };
		if (r.status === 500) return { how: 'failed', message: (await r.text()).trim() };
		if (r.ok && (r.headers.get('content-type') ?? '').includes('application/json')) {
			const body = (await r.json()) as { folder?: unknown };
			if (typeof body.folder === 'string' && body.folder !== '') return { how: 'shell', path: body.folder };
		}
	} catch {
		// no shell behind the page: a browser
	}
	return { how: 'none' };
}
