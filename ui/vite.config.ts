import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [sveltekit()],
	// tiny-auth-ui is linked from a sibling folder while it is unpublished, and has its own
	// node_modules: without this the page would run two copies of Svelte.
	// Under test, Svelte's browser build, or mount() is the server one and refuses to run.
	resolve: { dedupe: ['svelte'], ...(process.env.VITEST ? { conditions: ['browser'] } : {}) },
	server: {
		// In development the SPA is served by Vite and the API by the Go
		// binary, so /api is proxied across. In production the Go binary
		// serves both and there is no proxy.
		//
		// This is why the API base URL must stay EMPTY: code always fetches a
		// relative "/api/...". An absolute base would bypass this proxy and
		// produce CORS failures that look like server errors - the mistake in
		// the original sketch, which set VITE_API_BASE and configured a proxy
		// that could then never be used.
		//
		// When the orchestrator runs with its desktop guard on (dev.sh GUARD=1),
		// it wants the launch token on every request. The browser never sees it:
		// this proxy adds it, so the dev stack exercises the same checks the
		// desktop application will.
		proxy: {
			'/api': {
				// The API listens on 127.0.0.1 only; "localhost" can resolve to ::1 first.
				target: 'http://127.0.0.1:8080',
				changeOrigin: true,
				headers: process.env.XKL_LAUNCH_TOKEN
					? { Authorization: `Bearer ${process.env.XKL_LAUNCH_TOKEN}` }
					: {}
			}
		}
	},
	test: {
		include: ['src/**/*.{test,spec}.{js,ts}'],
		environment: 'node'
	}
});
