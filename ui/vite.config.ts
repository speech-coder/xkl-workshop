import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [sveltekit()],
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
		proxy: {
			'/api': {
				target: 'http://localhost:8080',
				changeOrigin: true
			}
		}
	},
	test: {
		include: ['src/**/*.{test,spec}.{js,ts}'],
		environment: 'node'
	}
});
