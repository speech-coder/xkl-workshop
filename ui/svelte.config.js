import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

/** @type {import('@sveltejs/kit').Config} */
export default {
	preprocess: vitePreprocess(),
	kit: {
		// A single-page app, compiled to static assets and embedded in the Go
		// binary (W21). `fallback` is what makes client-side routing work: any
		// unknown path is served index.html and the router takes over.
		adapter: adapter({
			pages: 'build',
			assets: 'build',
			fallback: 'index.html',
			precompress: false,
			strict: false
		}),
		prerender: { entries: [] },
		typescript: {
			// The browser tests and their config are TypeScript the generated project does not list, so an editor
			// read them as loose files, without the Node types (`process` was "not found" in playwright.config.ts).
			config: (config) => {
				config.include.push('../playwright.config.ts', '../e2e/**/*.ts');
				return config;
			}
		}
	}
};
