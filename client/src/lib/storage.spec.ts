import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetStorage, storage } from './storage.ts';

// The device's storage, and what happens when the browser refuses it.

class MapStorage {
	map = new Map<string, string>();
	full = false;
	get length() {
		return this.map.size;
	}
	key(i: number) {
		return [...this.map.keys()][i] ?? null;
	}
	getItem(k: string) {
		return this.map.get(k) ?? null;
	}
	setItem(k: string, v: string) {
		if (this.full) throw new DOMException('full', 'QuotaExceededError');
		this.map.set(k, v);
	}
	removeItem(k: string) {
		this.map.delete(k);
	}
}

afterEach(() => {
	vi.unstubAllGlobals();
	resetStorage();
});

describe('storage', () => {
	it('keeps values on the device when it can', () => {
		const local = new MapStorage();
		vi.stubGlobal('localStorage', local);
		resetStorage();
		storage.set('nightlight.a', '1');
		expect(local.getItem('nightlight.a')).toBe('1');
		expect(storage.get('nightlight.a')).toBe('1');
		expect(storage.keys()).toEqual(['nightlight.a']);
		storage.remove('nightlight.a');
		expect(storage.get('nightlight.a')).toBeNull();
	});

	it('keeps values in memory when the browser blocks storage', () => {
		// As Safari does with all cookies blocked: even reading it throws.
		Object.defineProperty(globalThis, 'localStorage', {
			configurable: true,
			get() {
				throw new DOMException('blocked', 'SecurityError');
			}
		});
		resetStorage();
		try {
			expect(storage.get('nightlight.a')).toBeNull();
			storage.set('nightlight.a', '1');
			storage.set('nightlight.guest.x', 't');
			expect(storage.get('nightlight.a')).toBe('1');
			expect(storage.keys().sort()).toEqual(['nightlight.a', 'nightlight.guest.x']);
			storage.remove('nightlight.a');
			expect(storage.get('nightlight.a')).toBeNull();
		} finally {
			delete (globalThis as { localStorage?: unknown }).localStorage;
		}
	});

	it('keeps a value the browser refused to save, as when storage is full', () => {
		const local = new MapStorage();
		vi.stubGlobal('localStorage', local);
		resetStorage();
		local.full = true;
		storage.set('nightlight.a', '1');
		expect(local.getItem('nightlight.a')).toBeNull();
		expect(storage.get('nightlight.a')).toBe('1');
		expect(storage.keys()).toEqual(['nightlight.a']);
	});

	it('reads back a refused write over an older value on the device', () => {
		const local = new MapStorage();
		vi.stubGlobal('localStorage', local);
		resetStorage();
		storage.set('nightlight.guest.x', 'old');
		local.full = true;
		storage.set('nightlight.guest.x', 'new');
		expect(local.getItem('nightlight.guest.x')).toBe('old');
		expect(storage.get('nightlight.guest.x')).toBe('new');
		expect(storage.keys()).toEqual(['nightlight.guest.x']);
		local.full = false;
		storage.set('nightlight.guest.x', 'newer');
		expect(storage.get('nightlight.guest.x')).toBe('newer');
	});
});
