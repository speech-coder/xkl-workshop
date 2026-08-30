/**
 * Three grounds: sand, light and dark.
 *
 * Sand is the reading ground - a warm paper background with dark warm-grey
 * ink - and is the default for a viewer whose system is not asking for dark.
 *
 * There is no longer an "Auto" button, but the system preference has not been
 * abandoned: it decides the FIRST view, before anyone has chosen. Someone
 * whose desktop is dark should not be handed a bright page on their first
 * visit merely because the toggle no longer says Auto. After a choice is made,
 * that choice governs and the system is not consulted again - which is what a
 * choice should mean.
 *
 * The chosen mode is stamped on <html data-theme>, and CSS resolves it.
 * Reading localStorage is wrapped because it throws outright in some contexts
 * - a private window with site data blocked - and a theme preference is not
 * worth an exception that takes the page down with it.
 */
export type ThemeMode = 'sand' | 'light' | 'dark';

const STORAGE_KEY = 'xkl.theme';

/** What a first-time viewer gets, from their system preference. */
export function systemDefault(): ThemeMode {
	try {
		return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'sand';
	} catch {
		return 'sand';
	}
}

export function readStoredMode(): ThemeMode {
	try {
		const raw = localStorage.getItem(STORAGE_KEY);
		if (raw === 'light' || raw === 'dark' || raw === 'sand') return raw;
	} catch {
		/* storage unavailable; the system default is a fine answer */
	}
	return systemDefault();
}

export function storeMode(mode: ThemeMode): void {
	try {
		localStorage.setItem(STORAGE_KEY, mode);
	} catch {
		/* the preference simply will not persist */
	}
}

/** The light-or-dark family a mode belongs to, for `color-scheme`. */
export function resolve(mode: ThemeMode): 'light' | 'dark' {
	return mode === 'dark' ? 'dark' : 'light';
}

export function apply(mode: ThemeMode): void {
	const root = document.documentElement;
	root.setAttribute('data-theme', mode);
	// Tells the browser how to paint form controls, scrollbars and the canvas
	// behind the page. Sand is a light ground, so it belongs to 'light'.
	root.style.colorScheme = resolve(mode);
}

export function nextMode(mode: ThemeMode): ThemeMode {
	return mode === 'sand' ? 'light' : mode === 'light' ? 'dark' : 'sand';
}
