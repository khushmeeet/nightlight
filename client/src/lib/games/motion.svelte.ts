/**
 * Motion for the boards: pieces, cards and dice move from where they were
 * to where the new position puts them, so a player can follow each move.
 *
 * Every movement is short enough to finish before the next bot move
 * (700ms apart), and a newer position always wins: a piece still moving
 * when the next one arrives jumps to its end and starts the new move.
 * Under reduced motion nothing travels; what changed fades in where it is.
 *
 * Things that move are heard too (see ../sound.svelte.ts): a card slides
 * and lands, a die rattles and strikes the table, a piece knocks down
 * when it gets where it is going. Under reduced motion they are heard at
 * once, as they appear.
 */
import { untrack } from 'svelte';
import type { Attachment } from 'svelte/attachments';
import type { TransitionConfig } from 'svelte/transition';
import { sfx } from '../sound.svelte.ts';

/** The app's settle curve (--ease-settle), for Web Animations. */
export const settle = 'cubic-bezier(0.2, 0.8, 0.2, 1)';

/** A cubic Bézier easing as a function of time, for Svelte transitions. */
function bezier(x1: number, y1: number, x2: number, y2: number) {
	const at = (a: number, b: number, t: number) => 3 * a * t * (1 - t) ** 2 + 3 * b * t * t * (1 - t) + t ** 3;
	return (x: number) => {
		if (x <= 0 || x >= 1) return x;
		let lo = 0;
		let hi = 1;
		let t = x;
		for (let i = 0; i < 20; i++) {
			const v = at(x1, x2, t);
			if (Math.abs(v - x) < 1e-4) break;
			if (v < x) lo = t;
			else hi = t;
			t = (lo + hi) / 2;
		}
		return at(y1, y2, t);
	};
}
export const settleFn = bezier(0.2, 0.8, 0.2, 1);

export function reducedMotion(): boolean {
	return typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
}

const TAG = 'nl-move';

/**
 * Plays a movement on an element, replacing any movement it was already
 * making (which ends where it was going). Under reduced motion the element
 * only fades in where it stands.
 */
export function play(el: Element, frames: Keyframe[], options: KeyframeAnimationOptions = {}) {
	for (const a of el.getAnimations()) if (a.id === TAG) a.cancel();
	if (reducedMotion()) {
		el.animate([{ opacity: 0.3 }, { opacity: 1 }], { duration: 120, easing: 'ease-out', id: TAG });
		return;
	}
	el.animate(frames, { duration: 220, easing: settle, fill: 'backwards', ...options, id: TAG });
}

export type Point = [x: number, y: number];

/** A sound to play some milliseconds from now: one of `sfx`, say. */
export type Cue = (delay: number) => void;

export interface Heard {
	/** Played as the piece lands on each square of its way but the last, such as a footstep. */
	step?: Cue;
	/** Played as it lands where it stops. */
	land?: Cue;
}

/**
 * Moves an element along a path to where it now stands. The path's points
 * are in the element's own units (an SVG's user units, or CSS pixels), and
 * the last point is where it now is. Each step may lift the piece a little
 * on the way, as a hop.
 */
export function travel(
	el: Element,
	path: Point[],
	{ perStep, lift = 0, delay = 0, sound }: { perStep: number; lift?: number; delay?: number; sound?: Heard }
) {
	if (path.length < 2) return;
	const steps = path.length - 1;
	if (sound) {
		if (reducedMotion()) sound.land?.(0);
		else for (let i = 1; i <= steps; i++) (i === steps ? sound.land : sound.step)?.(delay + perStep * i);
	}
	const [ex, ey] = path[path.length - 1];
	const at = ([x, y]: Point, up = 0) => ({ transform: `translate(${x - ex}px, ${y - ey - up}px)` });
	const frames: Keyframe[] = [];
	path.forEach((p, i) => {
		if (i > 0 && lift) {
			const q = path[i - 1];
			frames.push({ ...at([(p[0] + q[0]) / 2, (p[1] + q[1]) / 2], lift), offset: (i - 0.5) / steps });
		}
		frames.push({ ...at(p), offset: i / steps });
	});
	// One square is one step; a long glide eases out at the end, a walk
	// keeps an even pace and settles only on the last square.
	play(el, frames, { duration: perStep * steps, delay, easing: steps > 1 ? 'linear' : settle });
}

/**
 * Watches a value an element shows, and calls `moved` with the old and new
 * value each time it changes. Not when the element first appears, unless
 * `initial`: then `from` is undefined.
 */
export function watch<T>(
	get: () => T,
	moved: (el: Element, from: T, to: T) => void,
	{ initial = false }: { initial?: boolean } = {}
): Attachment {
	return (el) => {
		let first = true;
		let last: T;
		$effect(() => {
			const next = get();
			if (first ? initial : JSON.stringify(last) !== JSON.stringify(next)) {
				const from = last;
				untrack(() => moved(el, from, next));
			}
			first = false;
			last = next;
		});
	};
}

/**
 * A number that changes with each new roll of the dice, and is 0 when the
 * last move was not a roll: dice that come up the same still tumble.
 */
export function rollOf(table: { v: number; lastMove?: { move: string } }): number {
	return table.lastMove?.move.split(':')[0] === 'roll' ? table.v : 0;
}

/**
 * The faces a set of dice show. For a moment after a roll they show a few
 * random faces, then the real ones, so a roll reads as a roll.
 */
export class Roller {
	#shown = $state<(number | null)[]>([]);
	#timers: ReturnType<typeof setTimeout>[] = [];

	/** The face to draw for die i, whose real face is `real`. */
	face(i: number, real: number): number {
		return this.#shown[i] ?? real;
	}

	#set(i: number, face: number | null) {
		const next = [...this.#shown];
		next[i] = face;
		this.#shown = next;
	}

	/**
	 * Rolls `count` dice; those `kept` stay as they are. Each die shows a
	 * few faces as it spins (see `tumble`), the last being the real one.
	 */
	roll(count: number, kept: (i: number) => boolean = () => false) {
		for (const t of this.#timers) clearTimeout(t);
		this.#timers = [];
		this.#shown = [];
		if (reducedMotion()) return;
		const random = () => 1 + Math.floor(Math.random() * 6);
		for (let i = 0; i < count; i++) {
			if (kept(i)) continue;
			this.#set(i, random());
			edges.forEach((at, k) => {
				const last = k === edges.length - 1;
				this.#timers.push(setTimeout(() => this.#set(i, last ? null : random()), i * dieStagger + at * dieTime));
			});
		}
	}
}

/** How long a die takes to roll, and how far apart dice rolled together start. */
const dieTime = 620;
const dieStagger = 40;
/** When, as a share of the roll, a new face flashes up; the last is the real one. */
const edges = [0.1, 0.24, 0.38, 0.54];
/** When the dice have landed, for a piece that moves by them to set off. */
export const diceLanded = Math.round(0.72 * dieTime);

/**
 * A die thrown: it pops up, spins one full turn, slowing, while its faces
 * flash past, then lands with a small squash and bounce. One whole turn
 * means it comes to rest square, as it was.
 */
export function tumble(el: Element, i = 0) {
	sfx.die(i * dieStagger, diceLanded);
	const t = (deg: number, s: number) => `rotate(${deg}deg) scale(${s})`;
	play(
		el,
		[
			{ transform: t(0, 1), offset: 0, easing: 'ease-out' },
			{ transform: t(120, 1.18), offset: 0.18 },
			{ transform: t(270, 1.14), offset: 0.45, easing: 'ease-in' },
			// It lands: squashed a little, then a small bounce.
			{ transform: t(352, 0.92), offset: 0.72, easing: 'ease-out' },
			{ transform: t(362, 1.04), offset: 0.86, easing: 'ease-in-out' },
			{ transform: t(360, 1), offset: 1 }
		],
		{ duration: dieTime, delay: i * dieStagger, easing: 'linear' }
	);
}

/**
 * Shows a change to a number, such as "+$200", rising from beside it and
 * fading, so money that moves between players can be seen to move.
 */
export function flashChange(el: Element, text: string, good: boolean) {
	const tag = document.createElement('span');
	tag.textContent = text;
	tag.setAttribute('aria-hidden', 'true');
	tag.style.cssText = `position:absolute;right:0;bottom:60%;pointer-events:none;font-size:11.5px;font-weight:700;white-space:nowrap;color:${good ? '#1f7a4a' : '#c0392b'}`;
	if (getComputedStyle(el).position === 'static') (el as HTMLElement).style.position = 'relative';
	el.append(tag);
	const moving = !reducedMotion();
	const a = tag.animate(
		[
			{ opacity: 0, transform: moving ? 'translateY(0)' : 'none' },
			{ opacity: 1, transform: moving ? 'translateY(-10px)' : 'none', offset: 0.2 },
			{ opacity: 1, transform: moving ? 'translateY(-12px)' : 'none', offset: 0.7 },
			{ opacity: 0, transform: moving ? 'translateY(-16px)' : 'none' }
		],
		{ duration: 900, easing: 'ease-out' }
	);
	a.onfinish = a.oncancel = () => tag.remove();
}

/**
 * Where cards and tiles last stood, by name, so one that leaves a hand or a
 * pile can be shown flying from there to where it lands.
 */
// eslint-disable-next-line svelte/prefer-svelte-reactivity -- read only when a card lands, never drawn from
const seen = new Map<string, { rect: DOMRect; at: number }>();

/** Notes where each [data-fly] element under `root` stands now. */
export function remember(root: Element | undefined | null) {
	if (!root) return;
	const at = performance.now();
	for (const el of root.querySelectorAll<HTMLElement>('[data-fly]')) {
		seen.set(el.dataset.fly!, { rect: el.getBoundingClientRect(), at });
	}
}

/**
 * Notes where a group's cards stand before each change to `get`, so cards
 * leaving it can fly from there. Call it from a component's script: only
 * there does it run before the page changes.
 */
export function rememberBefore(root: () => Element | undefined, get: () => unknown) {
	$effect.pre(() => {
		get();
		untrack(() => remember(root()));
	});
}

/** Notes where one element stands now, under a name: a tile you just pressed, say. */
export function rememberOne(key: string, el: Element) {
	seen.set(key, { rect: el.getBoundingClientRect(), at: performance.now() });
}

function take(key: string): DOMRect | undefined {
	const s = seen.get(key);
	seen.delete(key);
	return s && performance.now() - s.at < 2000 ? s.rect : undefined;
}

const centre = (r: DOMRect): Point => [r.left + r.width / 2, r.top + r.height / 2];

/** The element a card comes from or goes to: a [data-origin] such as a player's hand. */
function origin(name: string | undefined): Element | null {
	return name ? document.querySelector(`[data-origin="${name}"]`) : null;
}

/**
 * Turns a distance on screen into the element's own units, through any
 * scaling, zoom or turning of the things it sits in (a pond of tiles is
 * turned to face its player): it measures how the element moves when
 * shifted along each of its own axes.
 */
function toLocal(el: Element, dx: number, dy: number): Point {
	const style = (el as HTMLElement | SVGElement).style;
	const keep = style.transform;
	const at = (t: string) => {
		style.transform = t;
		return centre(el.getBoundingClientRect());
	};
	const [x0, y0] = at('none');
	const [x1, y1] = at('translate(100px, 0)');
	const [x2, y2] = at('translate(0, 100px)');
	style.transform = keep;
	const [a, b, c, d] = [(x1 - x0) / 100, (y1 - y0) / 100, (x2 - x0) / 100, (y2 - y0) / 100];
	const det = a * d - b * c;
	if (Math.abs(det) < 1e-6) return [dx, dy];
	return [(d * dx - c * dy) / det, (a * dy - b * dx) / det];
}

/** How far, in its own units, an element must be shifted to sit over a rectangle on screen. */
function offsetTo(el: Element, here: DOMRect, there: DOMRect): Point {
	const [fx, fy] = centre(there);
	const [tx, ty] = centre(here);
	return toLocal(el, fx - tx, fy - ty);
}

/**
 * Flies an element in from a [data-origin], for things that arrive
 * without a Svelte transition, such as a tile drawn into a hand.
 */
export function flyFrom(el: Element, from: string, delay = 0) {
	const source = origin(from)?.getBoundingClientRect();
	const here = el.getBoundingClientRect();
	if (!source || !here.width) return;
	const [dx, dy] = offsetTo(el, here, source);
	play(el, [{ transform: `translate(${dx}px, ${dy}px) scale(0.7)`, opacity: 0.35 }, { transform: 'none', opacity: 1 }], {
		duration: 240,
		delay
	});
}

export interface ArriveParams {
	/** The card's name: if it was just seen elsewhere (in your hand, on a pile), it flies from there. */
	key?: string;
	/** Otherwise, the [data-origin] it comes from, such as another player's hand. */
	from?: string;
	delay?: number;
	duration?: number;
	/**
	 * What it sounds like: a card played (the default), one dealt, a tile
	 * set down or drawn, or nothing.
	 */
	sound?: 'card' | 'deal' | 'tile' | 'tileDraw' | 'none';
}

const arrivalSounds: Record<NonNullable<ArriveParams['sound']>, (delay: number, ms: number) => void> = {
	card: (d, ms) => sfx.card(d, ms),
	deal: (d, ms) => sfx.deal(d, ms),
	tile: (d, ms) => sfx.tile(d + ms * 0.85),
	tileDraw: (d, ms) => sfx.tileDraw(d, ms),
	none: () => {}
};

/**
 * A card or tile arriving: from where it was last seen, or from the
 * player or pile it came from, or else it settles in place.
 */
export function arrive(
	node: Element,
	{ key, from, delay = 0, duration = 240, sound = 'card' }: ArriveParams = {}
): TransitionConfig {
	const seenAt = key ? take(key) : undefined;
	const heard = arrivalSounds[sound];
	if (reducedMotion()) {
		heard(delay, 0);
		return { delay, duration: 120, css: (t) => `opacity: ${t}` };
	}
	const to = node.getBoundingClientRect();
	const source = seenAt ?? origin(from)?.getBoundingClientRect();
	heard(delay, source && to.width ? duration : 180);
	if (!source || !to.width) {
		return {
			delay,
			duration: 180,
			easing: settleFn,
			css: (t, u) => `transform: translateY(${-14 * u}px) scale(${0.96 + 0.04 * t}); opacity: ${t}`
		};
	}
	const [dx, dy] = offsetTo(node, to, source);
	// A card from a hand keeps its size on the way (a tile laid crosswise
	// keeps its area); one from a fan of backs grows from their size and
	// turns up as it comes.
	const s0 = seenAt
		? Math.sqrt((source.width * source.height) / (to.width * to.height))
		: Math.min(1, Math.max(0.5, source.height / to.height));
	const o0 = seenAt ? 1 : 0.35;
	return {
		delay,
		duration,
		easing: settleFn,
		css: (t, u) =>
			`transform: translate(${dx * u}px, ${dy * u}px) scale(${s0 + (1 - s0) * t}); opacity: ${o0 + (1 - o0) * t}`
	};
}

/**
 * A card leaving the table for a player's pile, such as a trick going to
 * its taker, heard as a sweep; or bets going into the pot, heard as chips.
 */
export function depart(
	node: Element,
	{
		to,
		delay = 0,
		duration = 220,
		sound = 'sweep'
	}: { to?: string; delay?: number; duration?: number; sound?: 'sweep' | 'chips' }
): TransitionConfig {
	if (sound === 'chips') sfx.chipsSlide(delay);
	else sfx.sweep(delay);
	if (reducedMotion()) return { delay, duration: 120, css: (t) => `opacity: ${t}` };
	const target = origin(to)?.getBoundingClientRect();
	const here = node.getBoundingClientRect();
	let dx = 0;
	let dy = 0;
	if (target && here.width) [dx, dy] = offsetTo(node, here, target);
	return {
		delay,
		duration,
		easing: settleFn,
		css: (t, u) => `transform: translate(${dx * u}px, ${dy * u}px) scale(${1 - 0.4 * u}); opacity: ${t}`
	};
}

/**
 * A piece taken off the board fades as it goes; one that only moved away
 * goes at once, since it is already shown moving.
 */
export function vanish(_node: Element, { taken = true, delay = 0 }: { taken?: boolean; delay?: number } = {}): TransitionConfig {
	if (!taken) return { duration: 0 };
	if (reducedMotion()) return { delay, duration: 120, css: (t) => `opacity: ${t}` };
	return { delay, duration: 150, css: (t) => `opacity: ${t}; transform: scale(${0.9 + 0.1 * t})` };
}

/**
 * Which cards are new to a hand since it last changed, in order, so a
 * new hand can be dealt one card after another. Call `note` before the
 * page updates, from $effect.pre.
 */
export class Arrivals {
	#known: Set<string> | null = null;
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- read only when a card lands, never drawn from
	#fresh = new Map<string, number>();

	note(keys: string[]) {
		const before = this.#known;
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- as above
		this.#fresh = new Map((before ? keys.filter((k) => !before.has(k)) : []).map((k, i) => [k, i]));
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- as above
		this.#known = new Set(keys);
	}

	/** Four or more cards at once is a deal. */
	get dealing(): boolean {
		return this.#fresh.size >= 4;
	}

	/**
	 * How to bring a card in: dealt cards come a beat apart, and quicker,
	 * the deck heard shuffling as the first one leaves it. `sound` is how
	 * one that comes on its own sounds; dealt tiles sound as tiles.
	 */
	params(key: string, from?: string, sound: ArriveParams['sound'] = 'card'): ArriveParams {
		if (!this.dealing) return { key, from, sound };
		const i = this.#fresh.get(key) ?? 0;
		if (i === 0 && sound === 'card') sfx.shuffle();
		const dealt = sound === 'card' ? 'deal' : sound === 'tileDraw' ? 'tile' : sound;
		return { key, from, delay: i * 25, duration: 180, sound: dealt };
	}
}

/** A stone or disc set down in place: it settles from a little above the board. */
export function setDown(_node: Element, { lift = 0.18 }: { lift?: number } = {}): TransitionConfig {
	if (reducedMotion()) return { duration: 120, css: (t) => `opacity: ${t}` };
	return { duration: 160, easing: settleFn, css: (t, u) => `opacity: ${0.4 + 0.6 * t}; transform: scale(${1 + lift * u})` };
}
