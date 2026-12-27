/**
 * Sound for the boards: recordings of cards, dice, pieces and chips (see
 * sounds/README.md), played as the motion they go with lands, so a move
 * can be heard as well as seen.
 *
 * Browsers let a page make sound only once someone has pressed something
 * on it. Until then nothing plays, and nothing is saved up for later: a
 * burst of old moves would be noise. Players can turn sound off; that is
 * kept on this device.
 */
import { untrack } from 'svelte';
import { storage } from '../storage.ts';

const files = import.meta.glob<string>('./sounds/*.mp3', { query: '?url', import: 'default', eager: true });

/** Each sound, with how loud it plays: the recordings differ, and a card should not drown in a dice throw. */
const levels = {
	/** A riffle, before a new hand is dealt. */
	shuffle: 0.9,
	/** A card slid off the deck: dealt or drawn. */
	'card-slide': 0.75,
	/** A card laid on the table. */
	'card-place': 1,
	/** Cards swept off the table: a trick taken, a hand folded, cards passed. */
	'card-sweep': 0.85,
	/** A handful of dice thrown. */
	dice: 1,
	/** One die thrown. */
	die: 1,
	/** A wooden piece set down. */
	wood: 0.7,
	/** A wooden piece knocked off, or a knock on the table. */
	'wood-hit': 0.8,
	/** A plastic token tapped down on the board, square by square. */
	token: 0.5,
	/** A glass stone placed on the board. */
	glass: 0.6,
	/** A tile clacked down. */
	tile: 0.6,
	/** One chip or disc laid down. */
	chip: 0.8,
	/** Chips pushed out as a bet. */
	chips: 0.9,
	/** Chips gathered in: a pot won, stones taken. */
	'chips-rake': 0.9,
	/** Money changing hands. */
	coins: 0.8,
	/** A latch: the jail door. */
	latch: 0.6,
	/** You won. */
	win: 0.35
};
export type Sound = keyof typeof levels;

/** Each sound's recordings, so the same thing twice does not sound the same. */
// eslint-disable-next-line svelte/prefer-svelte-reactivity -- filled once, never drawn from
const variants = new Map<Sound, string[]>();
for (const [path, url] of Object.entries(files)) {
	const name = path.slice('./sounds/'.length).replace(/-\d+\.mp3$/, '') as Sound;
	variants.set(name, [...(variants.get(name) ?? []), url]);
}

/**
 * The shortest time between two of the same sound, in seconds: a deal or
 * a castle moves several things at once, which should sound like one
 * quick run, not a pile-up.
 */
const minGap = 0.03;
/** A sound that would start this much later than meant (it was still loading) is dropped. */
const tooLate = 0.12;

const key = 'nightlight:sound';

class Sounds {
	/** Whether sound is on. */
	on = $state(true);

	#ctx: AudioContext | undefined;
	#out: GainNode | undefined;
	#buffers = new Map<string, Promise<AudioBuffer | null>>();
	#last = new Map<Sound, { at: number; url: string }>();

	constructor() {
		if (typeof window === 'undefined') return;
		this.on = storage.get(key) !== 'off';
		// The first press or key on the page lets it make sound. A touch
		// counts only as the finger lifts (pointerup, touchend, click), not
		// as it lands. Each press after that wakes sound that was stopped,
		// as iOS does after a call or a spell in the background.
		const unlock = () => {
			if (!this.on) return;
			const ctx = this.#context();
			if (ctx.state !== 'running') ctx.resume().catch(() => {});
		};
		for (const type of ['pointerdown', 'pointerup', 'touchend', 'click', 'keydown'])
			addEventListener(type, unlock, { capture: true });
	}

	toggle() {
		this.on = !this.on;
		storage.set(key, this.on ? 'on' : 'off');
		if (this.on) this.#context().resume().catch(() => {});
	}

	#context(): AudioContext {
		if (!this.#ctx) {
			this.#ctx = new AudioContext();
			this.#out = this.#ctx.createGain();
			this.#out.gain.value = 0.7;
			this.#out.connect(this.#ctx.destination);
			// All of them are small (400 KB in all); fetch them now, so the
			// first card played is heard as it lands.
			for (const urls of variants.values()) for (const url of urls) void this.#load(url);
		}
		return this.#ctx;
	}

	#load(url: string): Promise<AudioBuffer | null> {
		let b = this.#buffers.get(url);
		if (!b) {
			b = fetch(url)
				.then((r) => r.arrayBuffer())
				.then((data) => this.#ctx!.decodeAudioData(data))
				.catch(() => null);
			this.#buffers.set(url, b);
		}
		return b;
	}

	/**
	 * Plays a sound, `delay` milliseconds from now: when the piece it goes
	 * with lands. `volume` scales it, for a quieter step or tap.
	 */
	play(sound: Sound, { delay = 0, volume = 1 }: { delay?: number; volume?: number } = {}) {
		if (!this.on || typeof AudioContext === 'undefined') return;
		const ctx = this.#context();
		if (ctx.state !== 'running') return;
		const at = ctx.currentTime + Math.max(0, delay) / 1000;
		const last = this.#last.get(sound);
		if (last && Math.abs(at - last.at) < minGap) return;
		const urls = variants.get(sound) ?? [];
		if (!urls.length) return;
		// A different recording from last time, when there is one.
		const choices = urls.length > 1 ? urls.filter((u) => u !== last?.url) : urls;
		const url = choices[Math.floor(Math.random() * choices.length)];
		this.#last.set(sound, { at, url });
		void this.#load(url).then((buffer) => {
			if (!buffer || ctx.currentTime > at + tooLate) return;
			const src = ctx.createBufferSource();
			src.buffer = buffer;
			// A touch faster or slower each time, as no two throws are alike.
			src.playbackRate.value = 0.97 + Math.random() * 0.06;
			const gain = ctx.createGain();
			gain.gain.value = levels[sound] * volume;
			src.connect(gain).connect(this.#out!);
			src.start(Math.max(at, ctx.currentTime));
		});
	}
}

export const sound = new Sounds();

/**
 * Calls `heard` with each position a new move makes and the one before it,
 * for a board to play what the move sounds like. Not for the first position
 * shown (opening a table plays nothing), nor one that only sends the last
 * move again, as after a resignation. Call it from a board's script.
 */
export function onPosition<T extends { v: number; lastMove?: { v?: number } }>(
	get: () => T,
	heard: (now: T, before: T) => void
) {
	// A server older than the move's own version: each new position is taken as a move.
	const moveOf = (t: T) => t.lastMove && (t.lastMove.v ?? t.v);
	let before: T | undefined;
	$effect(() => {
		const now = get();
		void now.v;
		const prev = before;
		before = now;
		if (prev && now.lastMove && moveOf(now) !== moveOf(prev)) untrack(() => heard(now, prev));
	});
}
