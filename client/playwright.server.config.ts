import { defineConfig } from '@playwright/test';

// Games played in the browser against the real Go server and Postgres:
// bun run test:server-e2e. It needs Go, and a database at
// NIGHTLIGHT_E2E_DATABASE_URL (by default the one make db-up starts). The
// tests run the server themselves, so they can restart and kill it.
export default defineConfig({
	testDir: 'e2e',
	testMatch: '**/*.server.e2e.ts',
	globalSetup: './e2e/global-setup.ts',
	timeout: 120_000,
	expect: { timeout: 15_000 },
	// In CI the HTML report, with each failing test's server log, is kept.
	reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list'
});
