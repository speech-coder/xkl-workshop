import js from '@eslint/js';
import ts from 'typescript-eslint';
import globals from 'globals';

export default ts.config(
	js.configs.recommended,
	...ts.configs.recommended,
	{ ignores: ['node_modules/', 'schemas/'] },
	{
		files: ['**/*.ts'],
		languageOptions: { globals: { ...globals.node } },
		rules: {
			// TypeScript does this job and eslint cannot see type-only names.
			'no-undef': 'off',
			'@typescript-eslint/no-unused-vars': [
				'error',
				{ argsIgnorePattern: '^_', varsIgnorePattern: '^_' }
			]
		}
	},
	{
		// W17 extends to these packages: they run in the browser, in Node and
		// in a Marimo bundle, so they import no framework and no browser or
		// Node API in src/. Only scripts/ and test/ may touch the file system.
		files: ['src/**/*.ts'],
		rules: {
			'no-restricted-imports': [
				'error',
				{
					patterns: [
						{ group: ['node:*', 'fs', 'path'], message: 'src/ must run in the browser too (W17, W41).' },
						{ group: ['svelte', 'svelte/*', '@sveltejs/*', '$app/*', '$lib/*', '$env/*'], message: 'No framework imports in these packages (W17).' }
					]
				}
			]
		}
	}
);
