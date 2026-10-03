import { defineConfig } from '@playwright/test';

/**
 * Browser tests against the cloud shape on this machine: a real Chromium, Caddy, the sign-in
 * service, and the orchestrator over Garage. They need that stack running, with two e-mail
 * addresses allowed to sign in, so they are started by `scripts/e2e.sh` (which makes the
 * addresses and the stack, and tears it down); run on their own, they say what is missing.
 */
export default defineConfig({
	testDir: 'e2e',
	// One stack, one inbox: tests that sign in share them, so one at a time.
	workers: 1,
	fullyParallel: false,
	retries: 0,
	timeout: 30_000,
	reporter: [['list']],
	use: {
		baseURL: process.env.PROXY_URL ?? 'http://localhost:8088',
		trace: 'retain-on-failure',
		screenshot: 'only-on-failure'
	},
	outputDir: 'e2e/.results'
});
