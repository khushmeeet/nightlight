/**
 * Sound for the tables: cards, dice, pieces, stones, tiles and chips.
 *
 * Every sound is a short recording from ./sounds (where they come from,
 * and how they were cut, is in scripts/sounds.sh). Most have a few takes;
 * each play picks one and varies its pitch a touch, so a deal of thirteen
 * cards or a walk of eight squares doesn't sound like one clip on repeat.
 *
 * Sounds are timed in milliseconds from now, so a board can line one up
 * with the motion that goes with it: a piece knocks down as it lands, not
 * as it sets off. Many recordings lead in before their main hit (a card
 * slides before it slaps down), so a clip is started early enough that
 * its hit falls at the time asked for.
 *
 * Browsers keep audio off until the page is touched, so the recordings
 * load, and the first sounds come, after the player's first press or key.
 * A player turns sound off and on from the table (see `sound.toggle`); it
 * stays as they left it on this device. Reduced motion leaves sound on:
 * the two are separate wishes.
 */
import { untrack } from 'svelte';

const storeKey = 'nightlight.sound';

/** Each recording's URL, by its path: "./sounds/card-place-2.mp3". */
const files = import.meta.glob<string>('./sounds/*.mp3', { query: '?url&no-inline', import: 'default', eager: true });

/** The sounds there are recordings of; each has one or more takes, "card-place-1", "card-place-2"… */
const clips = [
	'card-place',
	'card-flick',
	'card-slide',
	'card-sweep',
	'card-shuffle',
	'chip-lay',
	'chips-stack',
	'chips-handle',
	'die',
	'wood-knock',
	'wood-clack',
	'wood-clatter',
	'wood-double',
	'wood-tap',
	'tick',
	'chime-turn',
	'chime-ask',
	'chime-win',
	'chime-lose',
	'chime-draw'
] as const;
type Clip = (typeof clips)[number];

/** The sounds with no recording in ./sounds: none, or a sound goes unheard. */
export function missingRecordings(): string[] {
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- built and read at once
	const groups = new Set(Object.keys(files).map((p) => p.slice(p.lastIndexOf('/') + 1, -'.mp3'.length).replace(/-\d+$/, '')));
	return clips.filter((c) => !groups.has(c));
}

interface Take {
	buffer: AudioBuffer;
	/** Seconds into the recording where its main hit is. */
	hit: number;
}

let ctx: AudioContext | null = null;
let out: GainNode | null = null;
let loading: Promise<void> | null = null;
/** The takes of each sound, by name without its number: "card-place". */
// eslint-disable-next-line svelte/prefer-svelte-reactivity -- filled once, never drawn from
const takes = new Map<string, Take[]>();
/** The take each sound last played, so the same one isn't heard twice running. */
// eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never drawn from
const lastTake = new Map<string, number>();
/** Sounds before this time (performance.now()) are skipped: see `hush`. */
let quietUntil = 0;
/** When each named sound last played, in AudioContext time, to merge repeats. */
// eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never drawn from
const lastAt = new Map<string, number>();

class SoundSetting {
	on = $state(true);

	constructor() {
		if (typeof localStorage !== 'undefined') this.on = localStorage.getItem(storeKey) !== 'off';
	}

	toggle() {
		this.on = !this.on;
		localStorage.setItem(storeKey, this.on ? 'on' : 'off');
		if (this.on) void wake().then(() => sfx.cardDown(0));
	}
}

/** Whether the tables make sound. */
export const sound = new SoundSetting();

/** Where a recording's main hit is: the first moment it comes near its loudest. */
function hitOf(buffer: AudioBuffer): number {
	const data = buffer.getChannelData(0);
	let peak = 0;
	for (const x of data) peak = Math.max(peak, Math.abs(x));
	const i = data.findIndex((x) => Math.abs(x) >= peak * 0.5);
	return Math.max(0, i) / buffer.sampleRate;
}

async function load(audio: AudioContext) {
	await Promise.all(
		Object.entries(files).map(async ([path, url]) => {
			const name = path.slice(path.lastIndexOf('/') + 1, -'.mp3'.length);
			try {
				const buffer = await audio.decodeAudioData(await (await fetch(url)).arrayBuffer());
				const group = name.replace(/-\d+$/, '');
				takes.set(group, [...(takes.get(group) ?? []), { buffer, hit: hitOf(buffer) }]);
			} catch {
				// A sound that won't load is a sound not heard; the game goes on.
			}
		})
	);
}

/** Starts audio, which browsers allow only from a press or a key, and loads the recordings. */
function wake(): Promise<void> {
	if (typeof AudioContext === 'undefined') return Promise.resolve();
	if (!ctx) {
		ctx = new AudioContext({ latencyHint: 'interactive' });
		out = ctx.createGain();
		out.gain.value = 1;
		// A gentle limiter, so a deal or a pile of chips never clips.
		const limit = ctx.createDynamicsCompressor();
		limit.threshold.value = -8;
		limit.knee.value = 6;
		limit.ratio.value = 8;
		limit.attack.value = 0.002;
		limit.release.value = 0.12;
		out.connect(limit).connect(ctx.destination);
		loading = load(ctx);
	}
	const resumed = ctx.state === 'suspended' ? ctx.resume() : Promise.resolve();
	return Promise.all([resumed, loading]).then(() => {});
}

if (typeof window !== 'undefined') {
	for (const type of ['pointerdown', 'keydown'] as const) {
		window.addEventListener(type, () => sound.on && void wake(), { capture: true, passive: true });
	}
}

/**
 * Keeps quiet for a moment: a board calls this as it first appears, so
 * the position it opens on (a last move, dice already thrown) is shown
 * moving but not heard.
 */
export function hush(ms = 600) {
	quietUntil = Math.max(quietUntil, performance.now() + ms);
}

/** A random number near 1, for small differences between plays. */
const vary = (by: number) => 1 + (Math.random() * 2 - 1) * by;

interface Play {
	gain?: number;
	/** How far the pitch (and speed) may stray from the recording, either way. */
	spread?: number;
	/** The pitch to play at, before `spread`. */
	rate?: number;
	/** Line up the recording's start, not its main hit, with the time asked for. */
	fromStart?: boolean;
	/** Skip it if a sound of this name already plays within `gap` ms of then. */
	name?: string;
	gap?: number;
	/** Play even while the page is hidden: for the table calling you back. */
	evenHidden?: boolean;
}

/** Plays a take of `clip`, its hit (or start) `delay` ms from now. */
function play(
	clip: Clip,
	delay: number,
	{ gain = 1, spread = 0.04, rate = 1, fromStart = false, name, gap = 0, evenHidden = false }: Play = {}
) {
	if (!sound.on || !ctx || !out || ctx.state !== 'running') return;
	if (!evenHidden && typeof document !== 'undefined' && document.hidden) return;
	if (performance.now() < quietUntil) return;
	const options = takes.get(clip);
	if (!options?.length) return;
	const now = ctx.currentTime + 0.005;
	const at = now + Math.max(0, delay) / 1000;
	if (name) {
		const prev = lastAt.get(name);
		if (prev !== undefined && Math.abs(at - prev) < gap / 1000) return;
		lastAt.set(name, at);
	}
	// A different take from last time, when there is one.
	let k = Math.floor(Math.random() * options.length);
	if (options.length > 1 && k === lastTake.get(clip)) k = (k + 1) % options.length;
	lastTake.set(clip, k);
	const take = options[k];

	const speed = rate * vary(spread);
	const lead = fromStart ? 0 : take.hit / speed;
	let start = at - lead;
	let offset = 0;
	if (start < now) {
		offset = (now - start) * speed;
		start = now;
	}
	const src = ctx.createBufferSource();
	src.buffer = take.buffer;
	src.playbackRate.value = speed;
	const level = ctx.createGain();
	level.gain.value = gain;
	src.connect(level).connect(out);
	src.start(start, offset);
}

// Each sound takes `delay`, in milliseconds from now: when it lands.
export const sfx = {
	/** A card landing on the felt. */
	cardDown: (delay = 0, gain = 1) => play('card-place', delay, { gain: 0.75 * gain, name: 'cardDown', gap: 20 }),

	/** A card sliding across the cloth, from `delay`. */
	cardSlide: (delay = 0, gain = 1) =>
		play('card-slide', delay, { gain: 0.45 * gain, fromStart: true, name: 'cardSlide', gap: 20 }),

	/** A card thrown or played, landing `ms` after it sets off. */
	card: (delay = 0, ms = 240) => sfx.cardDown(delay + ms * 0.8),

	/** A card turned face up. */
	cardFlip: (delay = 0) => play('card-flick', delay, { gain: 0.55, name: 'cardFlip', gap: 30 }),

	/** One card dealt off the deck, landing `ms` later. */
	deal: (delay = 0, ms = 180) => play('card-flick', delay + ms * 0.5, { gain: 0.5, name: 'deal', gap: 12 }),

	/** The deck shuffled. */
	shuffle: (delay = 0) => play('card-shuffle', delay, { gain: 0.7, fromStart: true, name: 'shuffle', gap: 400 }),

	/** A trick gathered up and swept to its taker. */
	sweep: (delay = 0) => play('card-sweep', delay + 150, { gain: 0.55, name: 'sweep', gap: 120 }),

	/** A die thrown: it lands `landAt` ms after `delay`, and bounces. */
	die: (delay = 0, landAt = 446) => play('die', delay + landAt, { gain: 0.8 }),

	/** A wooden chess piece set down on the board. */
	piece: (delay = 0, gain = 1) => play('wood-knock', delay, { gain: 0.6 * gain, name: 'piece', gap: 40 }),

	/** A piece taken: the taker comes down hard, and the taken piece knocks over. */
	capture: (delay = 0) => {
		sfx.piece(delay, 1.4);
		play('wood-clatter', delay + 60, { gain: 0.28 });
	},

	/** A checker (draughts or backgammon) set down on the board or a stack. */
	checker: (delay = 0, gain = 1) =>
		play('wood-knock', delay, { gain: 0.5 * gain, name: 'checker', gap: 35 }),

	/** Pieces taken off the board and dropped aside. */
	takenAway: (delay = 0) => play('wood-clatter', delay, { gain: 0.25, name: 'takenAway', gap: 120 }),

	/** A Go stone played: a click on the wooden board. */
	stone: (delay = 0) => play('wood-knock', delay, { gain: 0.6, name: 'stone', gap: 40 }),

	/** Captured stones picked up into the lid. */
	stonesTaken: (delay = 0) =>
		play('chips-handle', delay, { gain: 0.45, fromStart: true, name: 'stonesTaken', gap: 150 }),

	/** A disc dropped into a column, landing `fallMs` after `delay`. */
	disc: (delay = 0, fallMs = 0) => play('chips-stack', delay + fallMs, { gain: 0.7, rate: 0.9, name: 'disc', gap: 60 }),

	/** A token's footstep as it hops a square on its way. */
	hop: (delay = 0, gain = 1) => play('wood-tap', delay, { gain: 0.3 * gain, name: 'hop', gap: 25 }),

	/** A token arriving where it stops. */
	tokenDown: (delay = 0) => play('wood-knock', delay, { gain: 0.45, name: 'tokenDown', gap: 40 }),

	/** A token knocked back home: it slides away and lands. */
	sentHome: (delay = 0) => {
		play('card-slide', delay, { gain: 0.3, fromStart: true, name: 'sentHome', gap: 100 });
		sfx.tokenDown(delay + 240);
	},

	/** A domino or mahjong tile set down. */
	tile: (delay = 0, gain = 1) => play('wood-clack', delay, { gain: 0.55 * gain, name: 'tile', gap: 25 }),

	/** A hand of tiles laid face up, one after another, as a player shows a win. */
	tilesDown: (delay = 0, count = 8) => {
		for (let k = 0; k < count; k++) play('wood-clack', delay + k * 45 * vary(0.2), { gain: 0.4, spread: 0.08 });
	},

	/** Tiles washed face down on the table before a hand. */
	tileShuffle: (delay = 0) => {
		for (let k = 0; k < 4; k++)
			play('wood-clatter', delay + k * 150 + Math.random() * 60, { gain: 0.25, rate: 0.9, spread: 0.1, fromStart: true });
	},

	/** A tile drawn from the wall or the boneyard, landing `ms` later. */
	tileDraw: (delay = 0, ms = 240) => {
		play('card-slide', delay, { gain: 0.2, fromStart: true, name: 'tileDraw', gap: 25 });
		sfx.tile(delay + ms * 0.85, 0.6);
	},

	/** Chips put down: one or two laid, a few stacked, many handled. */
	chips: (delay = 0, count = 3) =>
		play(count <= 2 ? 'chip-lay' : count <= 4 ? 'chips-stack' : 'chips-handle', delay, {
			gain: 0.55,
			name: 'chips',
			gap: 80
		}),

	/** Bets pushed across the felt into the pot. */
	chipsSlide: (delay = 0) => play('chips-handle', delay, { gain: 0.55, fromStart: true, name: 'chipsSlide', gap: 200 }),

	/** Knuckles on the table: two for a check in poker or a pass, one for a knock in gin. */
	knock: (delay = 0, times = 2) =>
		times >= 2
			? play('wood-double', delay, { gain: 0.9, fromStart: true, name: 'knock', gap: 200 })
			: play('wood-knock', delay, { gain: 0.7, rate: 0.85, name: 'knock', gap: 200 }),

	/** Money changing hands. */
	coins: (delay = 0, good = true) => play('chip-lay', delay, { gain: 0.45, rate: good ? 1 : 0.9, name: 'coins', gap: 150 }),

	/** A score written down. */
	score: (delay = 0) => play('tick', delay, { gain: 0.3, name: 'score', gap: 100 }),

	/** Your turn, after a wait. Heard even from another tab. */
	turn: (delay = 0) => play('chime-turn', delay, { gain: 0.6, spread: 0, fromStart: true, evenHidden: true, name: 'chime', gap: 300 }),

	/** Someone asks something of you: a draw offer, a rematch. */
	ask: (delay = 0) => play('chime-ask', delay, { gain: 0.55, spread: 0, fromStart: true, evenHidden: true, name: 'chime', gap: 300 }),

	/** The game won. */
	win: (delay = 0) => play('chime-win', delay, { gain: 0.6, spread: 0, fromStart: true, evenHidden: true, name: 'chime', gap: 300 }),

	/** The game lost. */
	lose: (delay = 0) => play('chime-lose', delay, { gain: 0.55, spread: 0, fromStart: true, evenHidden: true, name: 'chime', gap: 300 }),

	/** A draw, or a game that ends without a winner. */
	drawn: (delay = 0) => play('chime-draw', delay, { gain: 0.55, spread: 0, fromStart: true, evenHidden: true, name: 'chime', gap: 300 })
};

export type Sound = keyof typeof sfx;

/**
 * Calls `heard` each time a new move arrives on a table, with the move,
 * the view after it and the view before it. Not for the position a board
 * opens on. Call it from a board's script.
 */
export function onMove<V>(
	table: () => { v: number; view: V; lastMove?: { seat: number; move: string } },
	heard: (move: { seat: number; move: string }, view: V, before: V | undefined) => void
) {
	let lastV: number | undefined;
	let before: V | undefined;
	$effect(() => {
		const { v, view, lastMove } = table();
		untrack(() => {
			if (lastV !== undefined && v > lastV && lastMove) heard(lastMove, view, before);
			lastV = v;
			before = view;
		});
	});
}
