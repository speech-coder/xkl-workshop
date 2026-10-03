import js from '@eslint/js';
import ts from 'typescript-eslint';
import svelte from 'eslint-plugin-svelte';
import globals from 'globals';

export default ts.config(
	js.configs.recommended,
	...ts.configs.recommended,
	...svelte.configs['flat/recommended'],
	{
		ignores: ['build/', '.svelte-kit/', 'node_modules/']
	},
	{
		// Browser globals for everything that runs in the page. no-undef is
		// switched off for TypeScript because the compiler already does that
		// job, and better - eslint cannot see type-only declarations.
		files: ['**/*.{ts,svelte}'],
		languageOptions: {
			globals: { ...globals.browser }
		},
		rules: {
			'no-undef': 'off',
			// A leading underscore is the convention for "declared to document
			// the signature, deliberately unused" - which is what the no-op
			// default for a callback prop is.
			'@typescript-eslint/no-unused-vars': [
				'error',
				{ argsIgnorePattern: '^_', varsIgnorePattern: '^_' }
			]
		}
	},
	{
		// svelte-eslint-parser needs the TypeScript parser handed to it for
		// <script lang="ts"> blocks; without this it stops at the first type
		// annotation.
		files: ['**/*.svelte', '**/*.svelte.ts'],
		languageOptions: {
			parserOptions: { parser: ts.parser }
		}
	},
	{
		// W17, and this is in on day one deliberately: it costs nothing now
		// and is a rewrite in month six.
		//
		// Components take everything through $props() and import nothing that
		// assumes a router, a page, an environment or an ambient store. That
		// buys two things - components testable in isolation with no SvelteKit
		// harness, and the ability to ship them as an ESM bundle exporting
		// render({ model, el }) for anywidget, so the same waveform and tier
		// lanes work inside a Marimo notebook.
		//
		// Composition, routing and data loading live in src/routes/, which may
		// import anything.
		files: ['src/lib/components/**/*.{svelte,ts}'],
		rules: {
			'no-restricted-imports': [
				'error',
				{
					patterns: [
						{
							group: ['$app/*', '$app'],
							message:
								'W17: components must not depend on SvelteKit. Take it as a prop; ' +
								'do the routing or navigation in src/routes/.'
						},
						{
							group: ['$env/*', '$env'],
							message:
								'W17: components must not read the environment. Pass configuration ' +
								'in as a prop.'
						},
						{
							group: ['$lib/stores/*', '$lib/stores'],
							message:
								'W17: components must not reach for ambient stores. Pass state and ' +
								'callbacks in as props.'
						}
					]
				}
			]
		}
	}
);
