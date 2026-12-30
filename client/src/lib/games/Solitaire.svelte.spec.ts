import '../../app.css';
import { tick } from 'svelte';
import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import Solitaire from './Solitaire.svelte';
import { frame, renderBoard, seats, state } from './testFrame.ts';

function view() {
	return {
		draw: 3,
		stock: 12,
		waste: ['TC', '4H', '7D'],
		wasteCount: 9,
		foundations: [[], [], ['AS', '2S', '3S'], ['AH']],
		columns: [
			{ hidden: 0, shown: ['KS', 'QH', 'JC'] },
			{ hidden: 1, shown: ['9D', '8S'] },
			{ hidden: 2, shown: ['6H'] },
			{ hidden: 3, shown: ['QS'] },
			{ hidden: 4, shown: ['7C'] },
			{ hidden: 5, shown: ['KD'] },
			{ hidden: 6, shown: ['5S', '4D'] }
		],
		moves: 48,
		score: 340,
		passes: 1,
		won: false
	};
}

const layout = () => page.getByRole('group', { name: 'Klondike layout' });

describe('Solitaire.svelte', () => {
	it('moves a card that can go only one place when it is pressed', async () => {
		const onmove = vi.fn();
		await renderBoard(Solitaire, {
			table: state(view(), ['draw', 'w-t1', 'undo', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await layout().getByRole('button', { name: '7 of diamonds' }).click();
		expect(onmove).toHaveBeenCalledWith('w-t1');
	});

	it('asks where a card goes when it can go to more than one place', async () => {
		const onmove = vi.fn();
		await renderBoard(Solitaire, {
			table: state(view(), ['draw', 't6-f', 't6-t0', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await layout().getByRole('button', { name: '4 of diamonds' }).click();
		expect(onmove).not.toHaveBeenCalled();
		await expect
			.element(layout().getByRole('button', { name: '4 of diamonds' }))
			.toHaveAttribute('aria-pressed', 'true');
		await expect
			.element(
				layout().getByRole('button', {
					name: 'Put it on the hearts foundation'
				})
			)
			.toBeVisible();
		await layout().getByRole('button', { name: 'Put it on column 1' }).click();
		expect(onmove).toHaveBeenCalledWith('t6-t0');
	});

	it('moves a run from the middle of a column', async () => {
		const onmove = vi.fn();
		await renderBoard(Solitaire, {
			table: state(view(), ['draw', 't0.1-t5', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await layout().getByRole('button', { name: 'jack of clubs' }).click({ force: true });
		expect(onmove).not.toHaveBeenCalled();
		// Only the top strip of a covered card shows.
		await layout()
			.getByRole('button', { name: 'queen of hearts' })
			.click({ position: { x: 30, y: 8 } });
		expect(onmove).toHaveBeenCalledWith('t0.1-t5');
	});

	// The 7 of clubs can sit on either red eight. Moving it across gets
	// nowhere, so the hint mustn't send it back and forth.
	function stuck(diamondsHome: string[]) {
		return {
			...view(),
			stock: 0,
			waste: ['5S', 'KH', '4S'],
			wasteCount: 3,
			foundations: [[], diamondsHome, [], []],
			columns: [
				{ hidden: 0, shown: ['JH'] },
				{ hidden: 1, shown: ['JD'] },
				{ hidden: 2, shown: ['8C'] },
				{ hidden: 3, shown: ['8H'] },
				{ hidden: 4, shown: ['9S', '8D', '7C'] },
				{ hidden: 5, shown: ['4D'] },
				{ hidden: 6, shown: ['8S'] }
			]
		};
	}

	it('hints at the stock rather than move a card between two piles that take it', async () => {
		await renderBoard(Solitaire, {
			table: state(stuck([]), ['draw', 't4.2-t3', 'undo', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove: vi.fn(),
			frame
		});

		await page.getByRole('button', { name: 'Hint' }).click();
		await expect
			.element(layout().getByRole('button', { name: 'Turn the waste back over, suggested' }))
			.toBeVisible();
		await expect.element(layout().getByRole('button', { name: '7 of clubs, suggested' })).not.toBeInTheDocument();
	});

	it('hints at moving part of a run when that lets a card go home', async () => {
		const home = ['AD', '2D', '3D', '4D', '5D', '6D', '7D'];
		await renderBoard(Solitaire, {
			table: state(stuck(home), ['draw', 't4.2-t3', 'undo', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove: vi.fn(),
			frame
		});

		await page.getByRole('button', { name: 'Hint' }).click();
		await expect.element(layout().getByRole('button', { name: '7 of clubs, suggested' })).toBeVisible();
	});

	/** Drags one card, held near its top, by a distance in the layout's own pixels. */
	async function dragBy(name: string, dx: number, dy: number, { drop = true } = {}) {
		const el = layout().getByRole('button', { name }).element() as HTMLElement;
		const zoom = Number(getComputedStyle(el.parentElement!).zoom);
		const r = el.getBoundingClientRect();
		const [x, y] = [r.left + 20, r.top + 8];
		const send = (type: string, f: number) =>
			el.dispatchEvent(
				new PointerEvent(type, {
					pointerId: 1,
					isPrimary: true,
					bubbles: true,
					clientX: x + dx * zoom * f,
					clientY: y + dy * zoom * f
				})
			);
		// A made-up pointer can't be captured.
		el.setPointerCapture = () => {};
		send('pointerdown', 0);
		send('pointermove', 0.5);
		send('pointermove', 1);
		await tick();
		if (!drop) return el;
		send('pointerup', 1);
		el.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }));
		await tick();
		return el;
	}

	async function dragging(legal: string[]) {
		const onmove = vi.fn();
		const props = { seats: seats('Mira Okafor'), me: 0, canMove: true, onmove, frame };
		const screen = await renderBoard(Solitaire, { ...props, table: state(view(), legal) });
		return { onmove, props, screen };
	}

	it('moves a card dragged to a column', async () => {
		const { onmove } = await dragging(['draw', 't6-f', 't6-t0', 'end']);
		// From column 7 to column 1, below its king, queen and jack.
		await dragBy('4 of diamonds', -6 * 77, 0);
		expect(onmove.mock.calls).toEqual([['t6-t0']]);
	});

	it('moves a card dragged with a real mouse, once', async () => {
		const { onmove } = await dragging(['draw', 'w-t1', 'end']);
		// The waste's only move is made by a press too: the click that ends
		// the drag mustn't make it again.
		await layout()
			.getByRole('button', { name: '7 of diamonds' })
			.dropTo(layout().getByRole('button', { name: '8 of spades' }), { force: true });
		expect(onmove.mock.calls).toEqual([['w-t1']]);
	});

	it('takes no press from a real mouse drag that goes nowhere', async () => {
		const { onmove } = await dragging(['draw', 'w-t1', 'end']);
		await layout()
			.getByRole('button', { name: '7 of diamonds' })
			.dropTo(layout().getByRole('button', { name: '4 of diamonds' }), { force: true });
		expect(onmove).not.toHaveBeenCalled();
	});

	it('takes a card dragged to any foundation', async () => {
		const { onmove } = await dragging(['draw', 't6-f', 't6-t0', 'end']);
		// Over the clubs' foundation, though it is a diamond.
		await dragBy('4 of diamonds', -3 * 77, -(112 + 6 * 9 + 24));
		expect(onmove.mock.calls).toEqual([['t6-f']]);
	});

	it('drags the cards on top along, and lights up where they can go', async () => {
		const { onmove } = await dragging(['draw', 't0.1-t5', 'end']);
		await dragBy('queen of hearts', 5 * 77, 20, { drop: false });
		const moved = (name: string) =>
			(layout().getByRole('button', { name }).element() as HTMLElement).style.transform;
		expect(moved('queen of hearts')).toMatch(/^translate\(385(\.\d+)?px, 20(\.\d+)?px\)$/);
		expect(moved('jack of clubs')).toBe(moved('queen of hearts'));
		expect(moved('king of spades')).toBe('');
		await expect.element(layout().getByRole('button', { name: 'Put it on column 6' })).toBeInTheDocument();
		expect(onmove).not.toHaveBeenCalled();
	});

	it('puts a card back when it is dropped where it cannot go', async () => {
		const { onmove } = await dragging(['draw', 't6-t0', 'end']);
		const el = await dragBy('4 of diamonds', -2 * 77, 0);
		expect(onmove).not.toHaveBeenCalled();
		expect(el.style.transform).toBe('');
	});

	it('holds a dropped card until the server answers, and puts it back if refused', async () => {
		const { onmove, props, screen } = await dragging(['draw', 't6-t0', 'end']);
		// As at a real table, no move can be made while one is in flight.
		onmove.mockImplementation(() => void screen.rerender({ canMove: false }));
		const el = await dragBy('4 of diamonds', -6 * 77, 0);
		expect(onmove).toHaveBeenCalledWith('t6-t0');
		expect(el.style.transform).not.toBe('');
		await screen.rerender({ canMove: props.canMove });
		expect(el.style.transform).toBe('');
	});

	it('turns over the stock, undoes and hints', async () => {
		const onmove = vi.fn();
		await renderBoard(Solitaire, {
			table: state(view(), ['draw', 'w-t1', 'undo', 'end']),
			seats: seats('Mira Okafor'),
			me: 0,
			canMove: true,
			onmove,
			frame
		});

		await page.getByRole('button', { name: /^Stock, 12 cards/ }).click();
		expect(onmove).toHaveBeenLastCalledWith('draw');
		await page.getByRole('button', { name: 'Undo' }).click();
		expect(onmove).toHaveBeenLastCalledWith('undo');
		await page.getByRole('button', { name: 'Hint' }).click();
		await expect
			.element(layout().getByRole('button', { name: '7 of diamonds, suggested' }))
			.toBeVisible();
	});
});
