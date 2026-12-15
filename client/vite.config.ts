import { defineConfig } from 'vitest/config';
import { playwright } from '@vitest/browser-playwright';
import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';

// The API and live tables run on the Go server; proxying keeps them
// same-origin, so the session cookie and CSRF checks just work.
const proxy = {
	'/api': { target: process.env.NIGHTLIGHT_API ?? 'http://localhost:8080', ws: true }
};

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},

			// The Go server serves the built app as a single-page app: any
			// path that isn't a file gets index.html (NIGHTLIGHT_WEB_DIR).
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	server: { proxy },
	preview: { proxy },
	test: {
		expect: { requireAssertions: true },
		// Component tests (*.svelte.spec.ts) run in Chromium; plain logic
		// tests (*.spec.ts) run in Node.
		projects: [
			{
				extends: './vite.config.ts',
				test: {
					name: 'client',
					browser: {
						enabled: true,
						provider: playwright(),
						instances: [{ browser: 'chromium', headless: true }]
					},
					include: ['src/**/*.svelte.{test,spec}.{js,ts}'],
					exclude: ['src/lib/server/**']
				}
			},

			{
				extends: './vite.config.ts',
				test: {
					name: 'server',
					environment: 'node',
					include: ['src/**/*.{test,spec}.{js,ts}'],
					exclude: ['src/**/*.svelte.{test,spec}.{js,ts}']
				}
			}
		]
	}
});
