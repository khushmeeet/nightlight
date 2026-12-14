// How each game's art sits on the page: the tinted well behind it, and
// the part of it a ticket stub shows.

const artBackground: Record<string, string> = {
	chess: '#f8f4ec',
	checkers: '#fbf3dc',
	'four-in-a-row': '#eaf6ef',
	hearts: '#fdeeea',
	eights: '#fff3e6',
	yacht: '#eef4fe',
	solitaire: '#eef4fe',
	landlord: '#f3eefd',
	backgammon: '#f8f4ec',
	go: '#fbf3dc',
	mahjong: '#eaf6ef'
};

const stubCrop: Record<string, string> = {
	chess: '18 2 124 102',
	checkers: '18 2 124 102',
	'four-in-a-row': '28 2 104 86'
};

export function artFor(game: string) {
	return {
		background: artBackground[game] ?? '#f8f4ec',
		crop: stubCrop[game] ?? '30 10 100 82'
	};
}
