/**
 * Light and dark, with the viewer's system setting as the default.
 *
 * Three states, not two. "System" is a real choice and the right default: a
 * viewer who has told their OS they want dark should get dark without asking
 * again, and one who switches at sunset should follow. Light and dark are
 * explicit overrides of that.
 *
 * The chosen mode is stamped on <html data-theme>, and CSS resolves it. Reading
 * localStorage is wrapped because it throws outright in some contexts — a
 * private window with site data blocked, for one — and a theme preference is
 * not worth an exception that takes the page down with it.
 */
export type ThemeMode = 'system' | 'light' | 'dark';

const STORAGE_KEY = 'xkl.theme';

export function readStoredMode(): ThemeMode {
	try {
		const raw = localStorage.getItem(STORAGE_KEY);
		if (raw === 'light' || raw === 'dark' || raw === 'system') return raw;
	} catch {
		/* storage unavailable; system is a fine answer */
	}
	return 'system';
}

export function storeMode(mode: ThemeMode): void {
	try {
		localStorage.setItem(STORAGE_KEY, mode);
	} catch {
		/* the preference simply will not persist */
	}
}

/** What the mode actually resolves to right now. */
export function resolve(mode: ThemeMode): 'light' | 'dark' {
	if (mode !== 'system') return mode;
	try {
		return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
	} catch {
		return 'dark';
	}
}

export function apply(mode: ThemeMode): void {
	const root = document.documentElement;
	// Only an explicit choice is stamped. Leaving the attribute off for
	// "system" is what lets the prefers-color-scheme media query stay in
	// charge, including when the viewer changes it while the page is open.
	if (mode === 'system') root.removeAttribute('data-theme');
	else root.setAttribute('data-theme', mode);
	root.style.colorScheme = resolve(mode);
}

export function nextMode(mode: ThemeMode): ThemeMode {
	return mode === 'system' ? 'light' : mode === 'light' ? 'dark' : 'system';
}
