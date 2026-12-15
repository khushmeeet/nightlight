// How each game's art sits on the page: the tinted well behind it, and
// the part of it a ticket stub shows.

const artBackground: Record<string, string> = {
	chess: '#f8f4ec',
	checkers: '#f6efe6',
	'four-in-a-row': '#eaf6ef',
	hearts: '#fdeeea',
	eights: '#fff3e6',
	yacht: '#eef4fe',
	solitaire: '#eef4fe',
	landlord: '#f3eefd',
	backgammon: '#f8f4ec',
	ludo: '#fdf3e2',
	spades: '#eef4fe',
	'gin-rummy': '#fdeeea',
	poker: '#eaf6ef',
	dominoes: '#f6efe6',
	go: '#fbf3dc',
	mahjong: '#eaf6ef'
};

const stubCrop: Record<string, string> = {
	chess: '18 2 124 102',
	'four-in-a-row': '28 2 104 86'
};

// The square a game screen's title icon shows.
const iconCrop: Record<string, string> = {
	chess: '36 13 88 88',
	hearts: '39 10 71 71',
	'four-in-a-row': '36 1 88 88'
};

export function artFor(game: string) {
	return {
		background: artBackground[game] ?? '#f8f4ec',
		crop: stubCrop[game] ?? '30 10 100 82',
		icon: iconCrop[game] ?? '36 6 88 88'
	};
}
