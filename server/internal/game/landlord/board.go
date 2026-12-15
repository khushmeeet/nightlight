package landlord

// Kinds of square.
const (
	KindStart    = "start"
	KindStreet   = "street"
	KindStation  = "station"
	KindUtility  = "utility"
	KindTax      = "tax"
	KindLuck     = "luck"
	KindPost     = "post"
	KindJail     = "jail"
	KindParking  = "parking"
	KindGoToJail = "gotojail"
)

// Square is one square of the board.
type Square struct {
	Name  string
	Kind  string
	Price int
	// Group is a street's colour group, 0 to 7, or -1.
	Group int
	// Rent is a street's rent with no houses up to a hotel (five).
	Rent  [6]int
	House int // the cost of a house
	Tax   int
}

func street(name string, price, group, house int, rent ...int) Square {
	s := Square{Name: name, Kind: KindStreet, Price: price, Group: group, House: house}
	copy(s.Rent[:], rent)
	return s
}

func plain(name, kind string) Square { return Square{Name: name, Kind: kind, Group: -1} }

func station(name string) Square {
	return Square{Name: name, Kind: KindStation, Price: 200, Group: -1}
}

func utility(name string) Square {
	return Square{Name: name, Kind: KindUtility, Price: 150, Group: -1}
}

func tax(name string, amount int) Square {
	return Square{Name: name, Kind: KindTax, Group: -1, Tax: amount}
}

// Board is the forty squares, from Start round to Crescent Hill.
var Board = [40]Square{
	plain("Start", KindStart),
	street("Mill Lane", 60, 0, 50, 2, 10, 30, 90, 160, 250),
	plain("Post", KindPost),
	street("Tanner Row", 60, 0, 50, 4, 20, 60, 180, 320, 450),
	tax("Income Tax", 200),
	station("North Station"),
	street("Elm Street", 100, 1, 50, 6, 30, 90, 270, 400, 550),
	plain("Luck", KindLuck),
	street("Rowan Walk", 100, 1, 50, 6, 30, 90, 270, 400, 550),
	street("Birch Road", 120, 1, 50, 8, 40, 100, 300, 450, 600),
	plain("Jail", KindJail),
	street("Rose Court", 140, 2, 100, 10, 50, 150, 450, 625, 750),
	utility("Gasworks"),
	street("Lilac Mews", 140, 2, 100, 10, 50, 150, 450, 625, 750),
	street("Peony Place", 160, 2, 100, 12, 60, 180, 500, 700, 900),
	station("East Station"),
	street("Copper Hill", 180, 3, 100, 14, 70, 200, 550, 750, 950),
	plain("Post", KindPost),
	street("Amber Way", 180, 3, 100, 14, 70, 200, 550, 750, 950),
	street("Saffron Rise", 200, 3, 100, 16, 80, 220, 600, 800, 1000),
	plain("Town Square", KindParking),
	street("Market Street", 220, 4, 150, 18, 90, 250, 700, 875, 1050),
	plain("Luck", KindLuck),
	street("Crown Lane", 220, 4, 150, 18, 90, 250, 700, 875, 1050),
	street("Guild Hall", 240, 4, 150, 20, 100, 300, 750, 925, 1100),
	station("South Station"),
	street("Harbour Road", 260, 5, 150, 22, 110, 330, 800, 975, 1150),
	street("Pier Walk", 260, 5, 150, 22, 110, 330, 800, 975, 1150),
	utility("Waterworks"),
	street("Lighthouse Row", 280, 5, 150, 24, 120, 360, 850, 1025, 1200),
	plain("Go to Jail", KindGoToJail),
	street("Garden Terrace", 300, 6, 200, 26, 130, 390, 900, 1100, 1275),
	street("Orchard Close", 300, 6, 200, 26, 130, 390, 900, 1100, 1275),
	plain("Post", KindPost),
	street("Meadow Gate", 320, 6, 200, 28, 150, 450, 1000, 1200, 1400),
	station("West Station"),
	plain("Luck", KindLuck),
	street("Regent Square", 350, 7, 200, 35, 175, 500, 1100, 1300, 1500),
	tax("Luxury Tax", 100),
	street("Crescent Hill", 400, 7, 200, 50, 200, 600, 1400, 1700, 2000),
}

const (
	jailSquare = 10
	startPay   = 200
	jailFine   = 50
	hotel      = 5 // houses on a square with a hotel
)

// groups lists the squares of each colour group.
var groups = func() [8][]int {
	var g [8][]int
	for i, s := range Board {
		if s.Kind == KindStreet {
			g[s.Group] = append(g[s.Group], i)
		}
	}
	return g
}()

// ownable reports whether a square can be bought.
func ownable(sq int) bool { return Board[sq].Price > 0 }

// Card is a Luck or Post card.
type Card struct {
	Text string `json:"text"`
	Do   string `json:"-"`
	N    int    `json:"-"`
	M    int    `json:"-"`
}

// What a card does.
const (
	doMove     = "move"     // advance to square N, collecting on passing Start
	doCollect  = "collect"  // collect N from the bank
	doPay      = "pay"      // pay N to the bank
	doJailCard = "jailcard" // keep to leave jail free
	doBack     = "back"     // go back N squares
	doJail     = "jail"     // go to jail
	doRepairs  = "repairs"  // pay N a house and M a hotel
	doStation  = "station"  // advance to the nearest station; pay double rent
	doUtility  = "utility"  // advance to the nearest utility; pay ten times the roll
	doBirthday = "birthday" // collect N from every other player
)

var luckCards = []Card{
	{"Advance to Start.", doMove, 0, 0},
	{"Take a walk up Crescent Hill.", doMove, 39, 0},
	{"Advance to Guild Hall. Collect $200 if you pass Start.", doMove, 24, 0},
	{"Advance to Rose Court. Collect $200 if you pass Start.", doMove, 11, 0},
	{"Catch the next train: advance to the nearest station and pay twice the rent.", doStation, 0, 0},
	{"Advance to the nearest utility. If it's owned, pay ten times your roll.", doUtility, 0, 0},
	{"The bank pays you a dividend of $50.", doCollect, 50, 0},
	{"Get out of jail free. Keep this card until you need it.", doJailCard, 0, 0},
	{"Go back three squares.", doBack, 3, 0},
	{"Go to jail. Do not pass Start.", doJail, 0, 0},
	{"Your roofs need fixing: pay $25 for each house and $100 for each hotel.", doRepairs, 25, 100},
	{"Speeding fine: pay $15.", doPay, 15, 0},
	{"Take a trip to North Station. Collect $200 if you pass Start.", doMove, 5, 0},
	{"Your building loan matures. Collect $150.", doCollect, 150, 0},
}

var postCards = []Card{
	{"Advance to Start.", doMove, 0, 0},
	{"A bank error in your favour: collect $200.", doCollect, 200, 0},
	{"The doctor's bill arrives: pay $50.", doPay, 50, 0},
	{"You sell some shares: collect $50.", doCollect, 50, 0},
	{"Get out of jail free. Keep this card until you need it.", doJailCard, 0, 0},
	{"Go to jail. Do not pass Start.", doJail, 0, 0},
	{"Your savings mature: collect $100.", doCollect, 100, 0},
	{"A tax refund: collect $20.", doCollect, 20, 0},
	{"It's your birthday: collect $10 from every player.", doBirthday, 10, 0},
	{"Your life insurance pays out: collect $100.", doCollect, 100, 0},
	{"A hospital bill: pay $100.", doPay, 100, 0},
	{"School fees are due: pay $50.", doPay, 50, 0},
	{"The street needs mending: pay $40 for each house and $115 for each hotel.", doRepairs, 40, 115},
	{"Your marrows win second prize at the show: collect $10.", doCollect, 10, 0},
	{"You inherit $100.", doCollect, 100, 0},
}
