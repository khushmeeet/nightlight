// The Nightlight server, run as a process for the tests of one worker,
// on a database given by NIGHTLIGHT_E2E_DATABASE_URL. Tests can stop,
// kill and start it while players are at a table.

import { test as base, expect, type Browser, type BrowserContext, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import net from 'node:net';

const databaseURL =
	process.env.NIGHTLIGHT_E2E_DATABASE_URL ?? 'postgres://nightlight:nightlight@localhost:5433/nightlight?sslmode=disable';

export class Server {
	#proc: ChildProcess | null = null;
	#exited: Promise<void> = Promise.resolve();
	/** What the server has logged, for when a test fails. */
	logs = '';

	constructor(readonly port: number) {}

	get url() {
		return `http://127.0.0.1:${this.port}`;
	}

	get running() {
		return this.#proc !== null;
	}

	/** Starts the server and waits until it answers. */
	async start() {
		if (this.#proc) return;
		const bin = process.env.NIGHTLIGHT_E2E_BIN;
		if (!bin) throw new Error('NIGHTLIGHT_E2E_BIN is not set: run with playwright.server.config.ts');
		const proc = spawn(bin, [], {
			env: {
				...process.env,
				DATABASE_URL: databaseURL,
				NIGHTLIGHT_ADDR: `127.0.0.1:${this.port}`,
				NIGHTLIGHT_BASE_URL: this.url,
				NIGHTLIGHT_WEB_DIR: process.env.NIGHTLIGHT_E2E_WEB,
				// Fixed, so guest passes outlive a restart, as in production.
				NIGHTLIGHT_SECRET: 'e2e-secret-e2e-secret-e2e-secret-e2e',
				NIGHTLIGHT_STOCKFISH: 'no-stockfish-here',
				NIGHTLIGHT_DEV: ''
			},
			stdio: ['ignore', 'pipe', 'pipe']
		});
		this.#proc = proc;
		this.#exited = new Promise((done) => proc.once('exit', () => done()));
		const keep = (b: Buffer) => (this.logs += b.toString());
		proc.stdout?.on('data', keep);
		proc.stderr?.on('data', keep);

		const deadline = Date.now() + 30_000;
		for (;;) {
			if (proc.exitCode !== null) throw new Error(`the server exited at start:\n${this.logs}`);
			try {
				if ((await fetch(`${this.url}/api/health`)).ok) return;
			} catch {
				// not listening yet
			}
			if (Date.now() > deadline) throw new Error(`the server did not start:\n${this.logs}`);
			await new Promise((r) => setTimeout(r, 100));
		}
	}

	/** Stops the server: SIGTERM as a deploy does, SIGKILL as a crash. */
	async stop(signal: 'SIGTERM' | 'SIGKILL' = 'SIGTERM') {
		const proc = this.#proc;
		if (!proc) return;
		proc.kill(signal);
		await this.#exited;
		this.#proc = null;
		if (signal === 'SIGTERM' && proc.exitCode !== 0) {
			throw new Error(`the server stopped with ${proc.exitCode}:\n${this.logs}`);
		}
	}
}

function freePort(): Promise<number> {
	return new Promise((resolve, reject) => {
		const l = net.createServer();
		l.once('error', reject);
		l.listen(0, '127.0.0.1', () => {
			const { port } = l.address() as net.AddressInfo;
			l.close(() => resolve(port));
		});
	});
}

export const test = base.extend<{ server: Server }, { workerServer: Server }>({
	workerServer: [
		// Playwright reads a fixture's dependencies from its first parameter.
		// eslint-disable-next-line no-empty-pattern
		async ({}, use) => {
			const server = new Server(await freePort());
			await server.start();
			await use(server);
			await server.stop();
		},
		{ scope: 'worker' }
	],
	// Each test gets the worker's server running, whatever the last test
	// did to it, and its log if it fails.
	server: async ({ workerServer }, use, testInfo) => {
		await workerServer.start();
		const from = workerServer.logs.length;
		await use(workerServer);
		if (testInfo.status !== testInfo.expectedStatus) {
			await testInfo.attach('server log', { body: workerServer.logs.slice(from), contentType: 'text/plain' });
		}
	},
	baseURL: async ({ server }, use) => use(server.url)
});

export { expect };

/** A player in a browser of their own. */
export type Player = { context: BrowserContext; page: Page };

let names = 0;

/** A handle no other run has used. */
export function uniqueHandle(prefix: string): string {
	return `${prefix}${Date.now().toString(36).slice(-5)}${(names++).toString(36)}${Math.floor(Math.random() * 36 ** 2).toString(36)}`;
}

/** A member, signed up and signed in. */
export async function member(browser: Browser, server: Server, prefix: string): Promise<Player & { handle: string }> {
	const context = await browser.newContext({ baseURL: server.url });
	const handle = uniqueHandle(prefix);
	const res = await context.request.post('/api/auth/signup', {
		data: { email: `${handle}@example.com`, password: `password-${handle}`, name: prefix, handle }
	});
	expect(res.status(), await res.text()).toBe(201);
	return { context, page: await context.newPage(), handle };
}

/** A guest, with nothing but a name to come. */
export async function guest(browser: Browser, server: Server): Promise<Player> {
	const context = await browser.newContext({ baseURL: server.url });
	return { context, page: await context.newPage() };
}

/** Gives a guest the pass for a table, as making or joining it does. */
export async function keepPass(p: Player, slug: string, token: string) {
	await p.context.addInitScript(([key, value]) => localStorage.setItem(key, value), [`nightlight.guest.${slug}`, token]);
}
