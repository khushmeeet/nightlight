// Class lists for the bevel pieces of the Round 3 designs, for elements
// that are plain HTML rather than components (inputs, links styled as
// buttons). Components in ./components use the same lists.

const focus = 'focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-blue';

/** Card-stock button; add one of the variants below. */
export const btnBase = [
	'mb-px box-border inline-flex cursor-pointer items-center justify-center gap-1.5 border',
	'leading-none font-semibold whitespace-nowrap no-underline',
	'transition-[transform,box-shadow,filter] duration-100',
	'active:translate-y-px active:shadow-pressed',
	'disabled:cursor-default disabled:opacity-60 disabled:active:translate-y-0',
	focus
].join(' ');

export const btnVariants = {
	default:
		'border-line-strong border-b-line-deep bg-linear-to-b from-white to-card text-ink shadow-btn hover:text-ink hover:brightness-103',
	primary:
		'border-blue-dark bg-linear-to-b from-blue-light to-blue text-white shadow-btn-primary hover:text-white',
	go: 'border-green-deep bg-linear-to-b from-green to-green-dark text-white shadow-btn-go hover:text-white',
	/** Card stock with red text, for a step that can't be undone, such as resigning. */
	dangerText:
		'border-line-strong border-b-line-deep bg-linear-to-b from-white to-card text-danger shadow-btn hover:text-danger hover:brightness-103',
	danger:
		'border-danger-dark bg-linear-to-b from-danger-light to-danger text-white shadow-btn-danger hover:text-white'
} as const;

// Each size sets its own height, padding, radius and type, so no two
// classes on a button compete.
export const btnSizes = {
	md: 'min-h-8 rounded-lg px-3 text-[13px] pointer-coarse:min-h-10',
	sm: 'min-h-[26px] rounded-[7px] px-2.5 text-xs',
	lg: 'min-h-9 rounded-lg px-[18px] text-sm pointer-coarse:min-h-10',
	icon: 'min-h-8 w-8 rounded-lg px-0 text-[13px] pointer-coarse:min-h-10 pointer-coarse:w-10'
} as const;

export type BtnVariant = keyof typeof btnVariants;
export type BtnSize = keyof typeof btnSizes;

export function btn(variant: BtnVariant = 'default', size: BtnSize = 'md'): string {
	return `${btnBase} ${btnVariants[variant]} ${btnSizes[size]}`;
}

const fieldBase = [
	'box-border min-h-8 rounded-lg border border-line-field bg-white px-[9px] py-[5px]',
	'leading-[1.3] text-ink inset-shadow-field placeholder:text-muted',
	'focus:outline-2 focus:outline-offset-1 focus:outline-blue pointer-coarse:min-h-10'
].join(' ');

// Fields stay at 16px on phones: iOS Safari zooms the page into a smaller one.

/** Inset text field. */
export const field = `${fieldBase} text-base sm:text-sm`;
/** The smaller field of the header rows: search, join code, add friend. */
export const fieldSm = `${fieldBase} text-base sm:text-[13px]`;

/** White panel with a warm border and soft shadow. */
export const panel = 'rounded-xl border border-line bg-white shadow-panel';

/** A text button that reads as a link. */
export const linkBtn = `cursor-pointer border-0 bg-transparent p-0.5 text-xs font-semibold text-blue hover:text-blue-dark hover:underline ${focus}`;

/** Small rounded label, such as a group name on a friend. */
export const chip =
	'inline-flex h-[22px] items-center gap-[5px] rounded-full border border-line bg-cream px-[7px] text-[11.5px] font-semibold text-ink-soft';

/** Header row of a panel section. */
export const panelHead = 'border-b border-line-soft bg-cream';

/** A row in a list of people. */
export const row =
	'flex items-center gap-3 border-t border-line-soft px-3.5 py-2.5 first:border-t-0 hover:bg-cream-soft';

/** Online and away status text colours. */
export const onlineText = 'text-green-dark';

/** Colours a new group can take: the dots of the designs. */
export const groupColours = [
	{ name: 'Green', hex: '#2b8254' },
	{ name: 'Coral', hex: '#e5603f' },
	{ name: 'Violet', hex: '#8a63d2' },
	{ name: 'Blue', hex: '#1a5ae0' },
	{ name: 'Amber', hex: '#c98a2b' },
	{ name: 'Pink', hex: '#d24f8a' },
	{ name: 'Sky', hex: '#3d8fd6' },
	{ name: 'Slate', hex: '#6f6b67' }
];

/** The quiet tones the server gives new accounts, offered in Settings. */
export const avatarColours = [
	'#b4533c',
	'#c98a2b',
	'#6f8f3d',
	'#2f7d6d',
	'#3c6e9e',
	'#5b5aa0',
	'#8a4f8c',
	'#a8456a',
	'#7a6a58',
	'#4f6470'
];

/** A section of a game's side panel. */
export const sideSection =
	'flex flex-col gap-2 border-t border-line-soft px-3.5 py-3 first:border-t-0';

/** The small grey note at the right of a side panel section's heading. */
export const sideNote = 'text-xs text-faint';
