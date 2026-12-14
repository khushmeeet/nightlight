package chess

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Squares are numbered 0 to 63 by rank, from White's side: a1 is 0, h1 is
// 7, a8 is 56 and h8 is 63.

// The two sides.
const (
	white = 0
	black = 1
)

// Pieces are FEN letters, upper case for White and lower case for Black:
// P pawn, N knight, B bishop, R rook, Q queen, K king.
const empty = '.'

// Castling rights.
const (
	whiteShort = 1 << iota
	whiteLong
	blackShort
	blackLong
)

// rightsLost lists the castling rights a move from or to a square ends:
// a king or rook leaving home, or a rook taken there.
var rightsLost = map[int]uint8{
	0:  whiteLong,
	4:  whiteShort | whiteLong,
	7:  whiteShort,
	56: blackLong,
	60: blackShort | blackLong,
	63: blackShort,
}

var (
	knightSteps = [][2]int{{1, 2}, {2, 1}, {2, -1}, {1, -2}, {-1, -2}, {-2, -1}, {-2, 1}, {-1, 2}}
	kingSteps   = [][2]int{{1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}}
	rookLines   = [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	bishopLines = [][2]int{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	queenLines  = append(append([][2]int{}, rookLines...), bishopLines...)
)

const startFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

// position is everything about a moment in the game that decides what
// comes next, as a FEN string records it.
type position struct {
	board    [64]byte
	turn     int   // the side to move
	castling uint8 // the castling rights left
	ep       int   // the square a pawn may take onto en passant, or -1
	halfmove int   // half-moves since the last capture or pawn move
	fullmove int   // starts at 1 and goes up after each Black move
}

// move is a move in UCI terms: from and to squares, and the piece a pawn
// becomes on the last rank. Castling is the king's move of two squares.
type move struct {
	from, to int
	promo    byte // 'q', 'r', 'b' or 'n' for a promotion, else 0
}

func (m move) String() string {
	s := squareName(m.from) + squareName(m.to)
	if m.promo != 0 {
		s += string(m.promo)
	}
	return s
}

func squareName(sq int) string {
	return string([]byte{byte('a' + sq%8), byte('1' + sq/8)})
}

// side is the side a piece belongs to, or -1 for an empty square.
func side(p byte) int {
	switch {
	case p == empty:
		return -1
	case p >= 'a':
		return black
	default:
		return white
	}
}

// kind is a piece's lower-case letter, whatever its side.
func kind(p byte) byte {
	if p >= 'A' && p <= 'Z' {
		return p + 'a' - 'A'
	}
	return p
}

// piece is the letter for a piece of kind k, given in lower case, on side s.
func piece(k byte, s int) byte {
	if s == white {
		return k - ('a' - 'A')
	}
	return k
}

// offset is the square df files and dr ranks away from sq, or -1 if that
// is off the board.
func offset(sq, df, dr int) int {
	f, r := sq%8+df, sq/8+dr
	if f < 0 || f > 7 || r < 0 || r > 7 {
		return -1
	}
	return r*8 + f
}

// forward is the rank step of side s's pawns.
func forward(s int) int {
	if s == white {
		return 1
	}
	return -1
}

// FEN -------------------------------------------------------------------------

func parseFEN(fen string) (position, error) {
	var p position
	f := strings.Fields(fen)
	if len(f) != 6 {
		return p, errors.New("chess: a FEN has six fields")
	}

	ranks := strings.Split(f[0], "/")
	if len(ranks) != 8 {
		return p, errors.New("chess: a FEN board has eight ranks")
	}
	for i, row := range ranks {
		r, file := 7-i, 0
		for _, c := range []byte(row) {
			switch {
			case c >= '1' && c <= '8':
				for range int(c - '0') {
					if file < 8 {
						p.board[r*8+file] = empty
					}
					file++
				}
			case strings.IndexByte("pnbrqkPNBRQK", c) >= 0:
				if file < 8 {
					p.board[r*8+file] = c
				}
				file++
			default:
				return p, fmt.Errorf("chess: bad piece %q in FEN", c)
			}
		}
		if file != 8 {
			return p, fmt.Errorf("chess: rank %d of the FEN is not eight squares", r+1)
		}
	}

	switch f[1] {
	case "w":
		p.turn = white
	case "b":
		p.turn = black
	default:
		return p, errors.New("chess: the side to move must be w or b")
	}

	if f[2] != "-" {
		for _, c := range f[2] {
			switch c {
			case 'K':
				p.castling |= whiteShort
			case 'Q':
				p.castling |= whiteLong
			case 'k':
				p.castling |= blackShort
			case 'q':
				p.castling |= blackLong
			default:
				return p, fmt.Errorf("chess: bad castling right %q in FEN", c)
			}
		}
	}

	p.ep = -1
	if f[3] != "-" {
		if len(f[3]) != 2 || f[3][0] < 'a' || f[3][0] > 'h' || (f[3][1] != '3' && f[3][1] != '6') {
			return p, fmt.Errorf("chess: bad en passant square %q in FEN", f[3])
		}
		p.ep = int(f[3][1]-'1')*8 + int(f[3][0]-'a')
	}

	var err1, err2 error
	p.halfmove, err1 = strconv.Atoi(f[4])
	p.fullmove, err2 = strconv.Atoi(f[5])
	if err1 != nil || err2 != nil || p.halfmove < 0 || p.fullmove < 1 {
		return p, errors.New("chess: bad move counters in FEN")
	}
	return p, nil
}

// fen writes the position in Forsyth–Edwards Notation.
func (p *position) fen() string {
	var b strings.Builder
	b.WriteString(p.placement())
	b.WriteString(" " + p.rights(p.ep))
	fmt.Fprintf(&b, " %d %d", p.halfmove, p.fullmove)
	return b.String()
}

// placement is the board part of the FEN.
func (p *position) placement() string {
	var b strings.Builder
	for r := 7; r >= 0; r-- {
		gap := 0
		for f := range 8 {
			c := p.board[r*8+f]
			if c == empty {
				gap++
				continue
			}
			if gap > 0 {
				b.WriteByte(byte('0' + gap))
				gap = 0
			}
			b.WriteByte(c)
		}
		if gap > 0 {
			b.WriteByte(byte('0' + gap))
		}
		if r > 0 {
			b.WriteByte('/')
		}
	}
	return b.String()
}

// rights is the FEN's side to move, castling and en passant fields, with
// ep as the en passant square.
func (p *position) rights(ep int) string {
	turn := "w"
	if p.turn == black {
		turn = "b"
	}
	castling := ""
	for _, c := range []struct {
		right  uint8
		letter string
	}{{whiteShort, "K"}, {whiteLong, "Q"}, {blackShort, "k"}, {blackLong, "q"}} {
		if p.castling&c.right != 0 {
			castling += c.letter
		}
	}
	if castling == "" {
		castling = "-"
	}
	epName := "-"
	if ep >= 0 {
		epName = squareName(ep)
	}
	return turn + " " + castling + " " + epName
}

// Attacks ---------------------------------------------------------------------

// king is the square of side s's king, or -1 if it has none.
func (p *position) king(s int) int {
	k := piece('k', s)
	for sq, c := range p.board {
		if c == k {
			return sq
		}
	}
	return -1
}

// attacked reports whether side by attacks sq.
func (p *position) attacked(sq, by int) bool {
	if sq < 0 {
		return false
	}
	pawn := piece('p', by)
	for _, df := range []int{-1, 1} {
		// A pawn attacks from one rank behind, as its side moves.
		if s := offset(sq, df, -forward(by)); s >= 0 && p.board[s] == pawn {
			return true
		}
	}
	if p.steps(sq, knightSteps, piece('n', by)) || p.steps(sq, kingSteps, piece('k', by)) {
		return true
	}
	rook, bishop, queen := piece('r', by), piece('b', by), piece('q', by)
	for _, d := range rookLines {
		if c := p.firstAlong(sq, d); c == rook || c == queen {
			return true
		}
	}
	for _, d := range bishopLines {
		if c := p.firstAlong(sq, d); c == bishop || c == queen {
			return true
		}
	}
	return false
}

// steps reports whether piece c stands one of steps away from sq.
func (p *position) steps(sq int, steps [][2]int, c byte) bool {
	for _, d := range steps {
		if s := offset(sq, d[0], d[1]); s >= 0 && p.board[s] == c {
			return true
		}
	}
	return false
}

// firstAlong is the first piece along line d from sq, or empty.
func (p *position) firstAlong(sq int, d [2]int) byte {
	for s := offset(sq, d[0], d[1]); s >= 0; s = offset(s, d[0], d[1]) {
		if p.board[s] != empty {
			return p.board[s]
		}
	}
	return empty
}

// inCheck reports whether the side to move is in check.
func (p *position) inCheck() bool {
	return p.attacked(p.king(p.turn), 1-p.turn)
}

// Moves -----------------------------------------------------------------------

// legalMoves lists every legal move for the side to move.
func (p *position) legalMoves() []move {
	pseudo := p.pseudoMoves()
	out := pseudo[:0]
	for _, m := range pseudo {
		next := p.play(m)
		if !next.attacked(next.king(p.turn), next.turn) {
			out = append(out, m)
		}
	}
	return out
}

// pseudoMoves lists the side to move's moves, some of which may leave its
// own king in check. Castling is already checked in full.
func (p *position) pseudoMoves() []move {
	out := make([]move, 0, 48)
	us := p.turn
	for sq, c := range p.board {
		if side(c) != us {
			continue
		}
		switch kind(c) {
		case 'p':
			out = p.pawnMoves(sq, out)
		case 'n':
			out = p.stepMoves(sq, knightSteps, out)
		case 'b':
			out = p.lineMoves(sq, bishopLines, out)
		case 'r':
			out = p.lineMoves(sq, rookLines, out)
		case 'q':
			out = p.lineMoves(sq, queenLines, out)
		case 'k':
			out = p.stepMoves(sq, kingSteps, out)
			out = p.castlingMoves(sq, out)
		}
	}
	return out
}

func (p *position) pawnMoves(sq int, out []move) []move {
	us, dir := p.turn, forward(p.turn)
	add := func(to int) {
		if to/8 == 0 || to/8 == 7 {
			for _, k := range []byte("qrbn") {
				out = append(out, move{sq, to, k})
			}
			return
		}
		out = append(out, move{from: sq, to: to})
	}
	if one := offset(sq, 0, dir); one >= 0 && p.board[one] == empty {
		add(one)
		home := 1
		if us == black {
			home = 6
		}
		if two := offset(sq, 0, 2*dir); sq/8 == home && p.board[two] == empty {
			add(two)
		}
	}
	for _, df := range []int{-1, 1} {
		to := offset(sq, df, dir)
		if to >= 0 && (side(p.board[to]) == 1-us || to == p.ep) {
			add(to)
		}
	}
	return out
}

func (p *position) stepMoves(sq int, steps [][2]int, out []move) []move {
	for _, d := range steps {
		if to := offset(sq, d[0], d[1]); to >= 0 && side(p.board[to]) != p.turn {
			out = append(out, move{from: sq, to: to})
		}
	}
	return out
}

func (p *position) lineMoves(sq int, lines [][2]int, out []move) []move {
	for _, d := range lines {
		for to := offset(sq, d[0], d[1]); to >= 0; to = offset(to, d[0], d[1]) {
			if s := side(p.board[to]); s == p.turn {
				break
			} else if out = append(out, move{from: sq, to: to}); s >= 0 {
				break
			}
		}
	}
	return out
}

// castlingMoves adds the castling moves of the king on sq: it must not be
// in check, pass through an attacked square or land on one.
func (p *position) castlingMoves(sq int, out []move) []move {
	them := 1 - p.turn
	for _, c := range []struct {
		right        uint8
		king, rook   int
		to           int
		empty, safe  []int
		kingP, rookP byte
	}{
		{whiteShort, 4, 7, 6, []int{5, 6}, []int{4, 5, 6}, 'K', 'R'},
		{whiteLong, 4, 0, 2, []int{1, 2, 3}, []int{4, 3, 2}, 'K', 'R'},
		{blackShort, 60, 63, 62, []int{61, 62}, []int{60, 61, 62}, 'k', 'r'},
		{blackLong, 60, 56, 58, []int{57, 58, 59}, []int{60, 59, 58}, 'k', 'r'},
	} {
		if sq != c.king || p.castling&c.right == 0 || p.board[c.king] != c.kingP || p.board[c.rook] != c.rookP {
			continue
		}
		ok := true
		for _, s := range c.empty {
			ok = ok && p.board[s] == empty
		}
		for _, s := range c.safe {
			ok = ok && !p.attacked(s, them)
		}
		if ok {
			out = append(out, move{from: sq, to: c.to})
		}
	}
	return out
}

// play returns the position after m, which must be at least pseudo-legal.
func (p position) play(m move) position {
	n := p
	c := p.board[m.from]
	taken := p.board[m.to]
	n.board[m.from] = empty
	n.board[m.to] = c
	n.ep = -1

	switch kind(c) {
	case 'p':
		if m.to == p.ep {
			// The pawn taken en passant stands behind the square moved to.
			n.board[m.to-8*forward(p.turn)] = empty
		}
		if m.promo != 0 {
			n.board[m.to] = piece(m.promo, p.turn)
		}
		if m.to-m.from == 16 || m.from-m.to == 16 {
			n.ep = (m.from + m.to) / 2
		}
	case 'k':
		switch {
		case m.to-m.from == 2: // short castling: the rook jumps to the king's other side
			n.board[m.from+1], n.board[m.from+3] = n.board[m.from+3], empty
		case m.from-m.to == 2:
			n.board[m.from-1], n.board[m.from-4] = n.board[m.from-4], empty
		}
	}

	n.castling &^= rightsLost[m.from] | rightsLost[m.to]
	if kind(c) == 'p' || taken != empty {
		n.halfmove = 0
	} else {
		n.halfmove++
	}
	if p.turn == black {
		n.fullmove++
	}
	n.turn = 1 - p.turn
	return n
}

// key identifies the position for the repetition rule: the same pieces on
// the same squares, the same side to move, and the same castling and en
// passant chances. legal is the side to move's legal moves; an en passant
// square only counts if a capture onto it is legal.
func (p *position) key(legal []move) string {
	ep := -1
	for _, m := range legal {
		if m.to == p.ep && kind(p.board[m.from]) == 'p' {
			ep = p.ep
			break
		}
	}
	return p.placement() + " " + p.rights(ep)
}

// Notation --------------------------------------------------------------------

// san writes m in Standard Algebraic Notation, without the check or mate
// sign. legal is every legal move in the position, to tell apart pieces
// of one kind that can reach the same square.
func (p *position) san(m move, legal []move) string {
	c := p.board[m.from]
	k := kind(c)
	if k == 'k' && (m.to-m.from == 2 || m.from-m.to == 2) {
		if m.to > m.from {
			return "O-O"
		}
		return "O-O-O"
	}
	capture := p.board[m.to] != empty || (k == 'p' && m.to == p.ep)
	file, rank := squareName(m.from)[:1], squareName(m.from)[1:]

	var b strings.Builder
	if k == 'p' {
		if capture {
			b.WriteString(file + "x")
		}
		b.WriteString(squareName(m.to))
		if m.promo != 0 {
			b.WriteString("=" + strings.ToUpper(string(m.promo)))
		}
		return b.String()
	}

	b.WriteString(strings.ToUpper(string(k)))
	rivals, sameFile, sameRank := false, false, false
	for _, o := range legal {
		if o.to == m.to && o.from != m.from && p.board[o.from] == c {
			rivals = true
			sameFile = sameFile || o.from%8 == m.from%8
			sameRank = sameRank || o.from/8 == m.from/8
		}
	}
	switch {
	case !rivals:
	case !sameFile:
		b.WriteString(file)
	case !sameRank:
		b.WriteString(rank)
	default:
		b.WriteString(file + rank)
	}
	if capture {
		b.WriteString("x")
	}
	b.WriteString(squareName(m.to))
	return b.String()
}

// Material --------------------------------------------------------------------

// deadDraw reports whether neither side has the pieces to checkmate in
// any way: kings alone, or with one knight between them, or with bishops
// that all stand on squares of one colour.
func (p *position) deadDraw() bool {
	knights, bishopColours := 0, 0
	for sq, c := range p.board {
		switch kind(c) {
		case empty, 'k':
		case 'n':
			knights++
		case 'b':
			bishopColours |= 1 << ((sq/8 + sq%8) % 2)
		default:
			return false
		}
	}
	return knights == 0 && bishopColours != 3 || knights == 1 && bishopColours == 0
}

// canMate reports whether side s could checkmate the other side by any
// series of legal moves, even with the other side's help. It decides
// whether running out of time loses or draws, and follows lichess: a
// knight mates against any other piece, and bishops of one colour against
// a knight, a pawn or a bishop of the other colour.
func (p *position) canMate(s int) bool {
	knights, bishopColours := 0, 0
	theirs, theirKnightsOrPawns, theirBishopColours := 0, false, 0
	for sq, c := range p.board {
		k := kind(c)
		if k == empty || k == 'k' {
			continue
		}
		colour := 1 << ((sq/8 + sq%8) % 2)
		if side(c) != s {
			theirs++
			theirKnightsOrPawns = theirKnightsOrPawns || k == 'n' || k == 'p'
			if k == 'b' {
				theirBishopColours |= colour
			}
			continue
		}
		switch k {
		case 'n':
			knights++
		case 'b':
			bishopColours |= colour
		default:
			return true // a pawn, rook or queen
		}
	}
	switch {
	case knights == 0 && bishopColours == 0:
		return false
	case knights > 1 || bishopColours == 3 || knights > 0 && bishopColours != 0:
		return true
	case knights == 1:
		return theirs > 0
	default: // bishops of one colour
		return theirKnightsOrPawns || theirBishopColours&^bishopColours != 0
	}
}
