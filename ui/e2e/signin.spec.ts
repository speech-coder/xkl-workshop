import { expect, test, type Browser, type Page } from '@playwright/test';
import { codeSince, inboxBefore } from './mailpit';

const ALICE = process.env.E2E_ALICE;
const BOB = process.env.E2E_BOB;

test.beforeAll(() => {
	if (!ALICE || !BOB) throw new Error('E2E_ALICE and E2E_BOB are the two allowed addresses: run scripts/e2e.sh');
});

const emailField = (p: Page) => p.getByLabel('Email address');
const codeField = (p: Page) => p.getByLabel(/code/i);

/** Through the real card: address, then the code from the inbox. `typed` shapes how the code is entered. */
async function signIn(page: Page, email: string, typed: (code: string) => string = (c) => c) {
	await page.goto('/');
	await emailField(page).fill(email);
	const before = await inboxBefore(email);
	await page.getByRole('button', { name: 'Send me a code' }).click();
	const code = await codeSince(email, before);
	await codeField(page).fill(typed(code));
	await page.getByRole('button', { name: /sign in|verify|continue/i }).click();
	await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible();
}

async function person(browser: Browser) {
	const ctx = await browser.newContext(); // its own cookies: another person's browser
	return { ctx, page: await ctx.newPage() };
}

test('signed out, the page is the card and nothing else asks for data', async ({ page }) => {
	const api: string[] = [];
	page.on('request', (r) => { if (new URL(r.url()).pathname.startsWith('/api/')) api.push(r.url()); });
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
	await expect(emailField(page)).toBeFocused();
	await expect(page.getByRole('button', { name: 'Sign out' })).toHaveCount(0);
	expect(api).toEqual([]);
});

test('a wrong code is refused in words, and the right one, entered with a space in it, signs in', async ({ page }) => {
	await page.goto('/');
	await emailField(page).fill(ALICE!);
	const before = await inboxBefore(ALICE!);
	await page.getByRole('button', { name: 'Send me a code' }).click();
	const code = await codeSince(ALICE!, before);

	await expect(codeField(page)).toBeFocused();
	await codeField(page).fill(code === '000000' ? '111111' : '000000');
	await page.getByRole('button', { name: /sign in|verify|continue/i }).click();
	await expect(page.getByRole('alert')).not.toBeEmpty();
	await expect(page.getByRole('button', { name: 'Sign out' })).toHaveCount(0);

	await codeField(page).fill(`${code.slice(0, 3)} ${code.slice(3)}`);
	await page.getByRole('button', { name: /sign in|verify|continue/i }).click();
	await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible();
});

test('the session survives a reload, and signing out ends it for good', async ({ page }) => {
	await signIn(page, ALICE!);
	await page.reload();
	await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible();

	await page.getByRole('button', { name: 'Sign out' }).click();
	await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
	expect((await page.request.get('/api/store/list')).status()).toBe(401);
	await page.reload();
	await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
});

test('two people each see only their own objects', async ({ browser }) => {
	const a = await person(browser);
	const b = await person(browser);
	const key = `corpora/e2e/probe-${Date.now()}.meta.json`;
	const url = `/api/store/objects/${key}`;
	try {
		await signIn(a.page, ALICE!);
		await signIn(b.page, BOB!);

		const put = await a.page.request.put(url, {
			headers: { 'If-None-Match': '*', 'Content-Type': 'application/json' },
			data: { schema: 'xkl.recording-meta/1', recording: { name: 'alice-only' } }
		});
		expect(put.status()).toBe(201);
		const rev = (await put.json()).rev as string;

		expect((await a.page.request.get(url)).status()).toBe(200);
		expect((await b.page.request.get(url)).status()).toBe(404);
		const bobList = JSON.stringify(await (await b.page.request.get('/api/store/list')).json());
		expect(bobList).not.toContain(key);
		const aliceList = JSON.stringify(await (await a.page.request.get('/api/store/list')).json());
		expect(aliceList).toContain(key);

		// Bob cannot remove it either.
		const del = await b.page.request.delete(url, { headers: { 'If-Match': `"${rev}"` } });
		expect(del.status()).toBeGreaterThanOrEqual(400);
		expect((await a.page.request.get(url)).status()).toBe(200);

		expect((await a.page.request.delete(url, { headers: { 'If-Match': `"${rev}"` } })).status()).toBe(200);
	} finally {
		await a.ctx.close();
		await b.ctx.close();
	}
});
