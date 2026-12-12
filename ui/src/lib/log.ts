/**
 * Says it in the console and, in the desktop window, in the terminal it was started from: the window has no console to open, and a
 * warning that only the console has is not seen (desktop/log.go). In a browser the shell's route is a 404, which is ignored.
 *
 * `detail` is what the system gave (an error, a list); it goes to the console as it is, and to the terminal as words.
 */
export function report(level: 'warn' | 'error', message: string, detail?: unknown, send: typeof fetch = (...a) => fetch(...a)): void {
	if (detail === undefined) console[level](message);
	else console[level](message, detail);
	try {
		const text = detail === undefined ? message : `${message}${detail instanceof Error || (detail as { name?: unknown })?.name ? ': ' : ' '}${words(detail)}`;
		void send('/__shell/log', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ level, message: text }) }).catch(() => {});
	} catch {
		// no shell, and nothing to do about it
	}
}

function words(d: unknown): string {
	const x = d as { name?: string; message?: string } | null;
	if (x && typeof x === 'object' && (x.name || x.message)) return [x.name, x.message].filter(Boolean).join(': ');
	try {
		return typeof d === 'string' ? d : JSON.stringify(d) ?? String(d);
	} catch {
		return String(d);
	}
}
