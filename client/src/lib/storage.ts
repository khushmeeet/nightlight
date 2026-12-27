// What this device remembers: guest passes, the guest name, the sound
// switch. It is localStorage when the browser allows it. Some browsers
// refuse it, by throwing on every use, as Safari does with all cookies
// blocked, or when it is full. Then values are kept in memory for this
// page instead, so the site still works and only forgets on reload.

const memory = new Map<string, string>();

/** localStorage, or null if this browser won't let the page use it. */
function local(): Storage | null {
	try {
		const s = globalThis.localStorage;
		if (!s) return null;
		// Reading is enough to find a blocked store. Writing here could
		// fail only because storage is full, which leaves what is saved
		// still worth reading.
		void s.length;
		return s;
	} catch {
		return null;
	}
}

let store: Storage | null | undefined;

function backing(): Storage | null {
	if (store === undefined) store = local();
	return store;
}

export const storage = {
	get(key: string): string | null {
		// Memory holds only writes the browser refused, so it is newer
		// than any copy on the device.
		const held = memory.get(key);
		if (held !== undefined) return held;
		try {
			return backing()?.getItem(key) ?? null;
		} catch {
			return null;
		}
	},
	set(key: string, value: string) {
		const s = backing();
		if (s) {
			try {
				s.setItem(key, value);
				memory.delete(key);
				return;
			} catch {
				// Refused, as when storage is full: kept in memory instead.
			}
		}
		memory.set(key, value);
	},
	remove(key: string) {
		memory.delete(key);
		try {
			backing()?.removeItem(key);
		} catch {
			// Nothing more to do.
		}
	},
	/** Every key held, on the device and in memory. */
	keys(): string[] {
		const out = new Set(memory.keys());
		const s = backing();
		if (s) {
			try {
				for (let i = 0; i < s.length; i++) {
					const key = s.key(i);
					if (key !== null) out.add(key);
				}
			} catch {
				// Memory's keys are all there are.
			}
		}
		return [...out];
	}
};

/** For tests: forget the memory copy and look at the browser again. */
export function resetStorage() {
	memory.clear();
	store = undefined;
}
