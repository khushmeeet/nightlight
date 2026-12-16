import { defineConfig } from '@playwright/test';

export default defineConfig({
	webServer: { command: 'npm run build && npm run preview', port: 4173 },
	testMatch: '**/*.e2e.{ts,js}',
	// These need the Go server and a database: playwright.server.config.ts.
	testIgnore: '**/*.server.e2e.ts'
});
