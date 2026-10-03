/**
 * The inbox, as a person would read it: Mailpit catches what tiny-auth-ws sends. Only the
 * message this test caused is read and removed, so the inbox may be shared.
 */
const MAIL = process.env.MAILPIT_URL ?? 'http://127.0.0.1:8025';

async function ids(to: string): Promise<string[]> {
	const res = await fetch(`${MAIL}/api/v1/search?query=${encodeURIComponent(`to:"${to}"`)}`);
	if (!res.ok) throw new Error(`Mailpit answered ${res.status}: is it running at ${MAIL}?`);
	return ((await res.json()) as { messages: { ID: string }[] }).messages.map((m) => m.ID);
}

/** What was in the inbox for this address before the action. */
export const inboxBefore = ids;

/** The code in the one new message to `to`, which is then deleted. */
export async function codeSince(to: string, before: string[], timeoutMs = 10_000): Promise<string> {
	const until = Date.now() + timeoutMs;
	for (;;) {
		const fresh = (await ids(to)).filter((id) => !before.includes(id));
		if (fresh.length > 1) throw new Error(`${fresh.length} new messages for ${to}: something else is sending to it`);
		if (fresh.length === 1) {
			const msg = (await (await fetch(`${MAIL}/api/v1/message/${fresh[0]}`)).json()) as { Text: string };
			const m = /\b(\d{6})\b/.exec(msg.Text);
			if (!m) throw new Error(`no six-digit code in the mail to ${to}`);
			await fetch(`${MAIL}/api/v1/messages`, {
				method: 'DELETE',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ IDs: [fresh[0]] })
			});
			return m[1];
		}
		if (Date.now() > until) throw new Error(`no mail for ${to} within ${timeoutMs} ms`);
		await new Promise((r) => setTimeout(r, 200));
	}
}
