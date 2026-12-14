// Paths the app sends people to that come from somewhere else, such as a
// link's ?next= after signing in.

import { resolve } from '$app/paths';
import type { ResolvedPathname } from '$app/types';

/**
 * Where to go after signing in or up. Only a path on this site, so a
 * link can't send people elsewhere; anything else goes home. The path
 * was taken from a page's own URL, so it already has any base path.
 */
export function safeNext(next: string | null): ResolvedPathname {
	return next && /^\/(?![/\\])/.test(next) ? (next as ResolvedPathname) : resolve('/');
}

/** A route with ?next= set to come back to the page at `here`. */
export function withNext(to: '/signin' | '/signup', here: string): ResolvedPathname {
	return here === resolve('/') ? resolve(to) : resolve(`${to}?next=${encodeURIComponent(here)}`);
}
