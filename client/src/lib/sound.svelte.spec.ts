import { flushSync } from 'svelte';
import { describe, expect, it } from 'vitest';
import { missingRecordings, onMove, sfx, sound } from './sound.svelte.ts';

// What the sound module hears, and when it keeps quiet. How the sounds
// sound is for ears, not tests.

describe('onMove', () => {
	it('hears each new move, not the position the board opens on', () => {
		const table = $state<{ v: number; view: { n: number }; lastMove?: { seat: number; move: string } }>({
			v: 3,
			view: { n: 3 },
			lastMove: { seat: 0, move: 'a' }
		});
		const heard: [string, number, number | undefined][] = [];
		const stop = $effect.root(() => {
			onMove(
				() => table,
				(m, after, before) => heard.push([m.move, after.n, before?.n])
			);
		});
		flushSync();
		expect(heard).toEqual([]);

		table.v = 4;
		table.view = { n: 4 };
		table.lastMove = { seat: 1, move: 'b' };
		flushSync();
		expect(heard).toEqual([['b', 4, 3]]);

		// A position with no move in it (a new game) is silent.
		table.v = 5;
		table.lastMove = undefined;
		flushSync();
		expect(heard).toHaveLength(1);
		stop();
	});
});

describe('sound', () => {
	it('remembers being turned off on this device', () => {
		const was = sound.on;
		if (!was) sound.toggle();
		sound.toggle();
		expect(sound.on).toBe(false);
		expect(localStorage.getItem('nightlight.sound')).toBe('off');
		sound.toggle();
		expect(localStorage.getItem('nightlight.sound')).toBe('on');
		if (!was) sound.toggle();
	});

	it('has a recording of every sound it plays', () => {
		expect(missingRecordings()).toEqual([]);
	});

	it('decodes every recording, each a short clip', async () => {
		const files = import.meta.glob<string>('./sounds/*.mp3', { query: '?url&no-inline', import: 'default', eager: true });
		const audio = new OfflineAudioContext(1, 44100, 44100);
		for (const [path, url] of Object.entries(files)) {
			const buffer = await audio.decodeAudioData(await (await fetch(url)).arrayBuffer());
			expect(buffer.duration, path).toBeGreaterThan(0.03);
			expect(buffer.duration, path).toBeLessThan(1);
		}
	});

	it('makes every sound without throwing, whether or not audio is allowed yet', () => {
		for (const play of Object.values(sfx)) expect(() => play()).not.toThrow();
	});
});
