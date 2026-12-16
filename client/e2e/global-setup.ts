// Builds the web app and the Go server once for a run of the server
// end-to-end tests. Each test worker then runs the server itself, serving
// the built app, so it can restart and kill it (see server.ts).

import { execFileSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const client = path.resolve(import.meta.dirname, '..');

export default function globalSetup() {
	// NIGHTLIGHT_E2E_BIN, if set, says where to build the server, so a run
	// in another copy of the code, as scripts/mutants.ts makes, doesn't
	// replace the binary another run is using.
	const bin = process.env.NIGHTLIGHT_E2E_BIN || path.join(os.tmpdir(), 'nightlight-e2e', 'nightlight');
	mkdirSync(path.dirname(bin), { recursive: true });
	// Set NIGHTLIGHT_E2E_SKIP_BUILD to reuse the app built last time.
	if (!process.env.NIGHTLIGHT_E2E_SKIP_BUILD) {
		execFileSync('npm', ['run', 'build'], { cwd: client, stdio: 'inherit' });
	}
	execFileSync('go', ['build', '-o', bin, './cmd/nightlight'], {
		cwd: path.resolve(client, '../server'),
		stdio: 'inherit'
	});
	process.env.NIGHTLIGHT_E2E_BIN = bin;
	process.env.NIGHTLIGHT_E2E_WEB = path.join(client, 'build');
}
