// Package tennis is the game itself without any drawing or sound: scoring, ball flight,
// shots, player movement and the computer players.
package tennis

import "strconv"

// Format says how long a match is.
type Format struct {
	Games int // games needed for a set; 0 makes the whole match one tie-break
	Sets  int // sets needed to win
}

// Won is the most important thing a point decided.
type Won int

const (
	WonPoint Won = iota
	WonGame
	WonSet
	WonMatch
)

type Score struct {
	Format   Format
	Pts      [2]int
	Games    [2]int
	Sets     [][2]int
	TieBreak bool
	GameNo   int // games finished in the match; drives whose turn it is to serve
	Winner   int // -1 until the match is over
}

func NewScore(f Format) Score {
	return Score{Format: f, TieBreak: f.Games == 0, Winner: -1}
}

func (s *Score) SetsWon(team int) int {
	n := 0
	for _, g := range s.Sets {
		if g[team] > g[1-team] {
			n++
		}
	}
	return n
}

// Point awards a point and reports what it won.
func (s *Score) Point(team int) Won {
	other := 1 - team
	s.Pts[team]++
	need := 4
	if s.TieBreak {
		need = 7
	}
	if s.Pts[team] < need || s.Pts[team] < s.Pts[other]+2 {
		if !s.TieBreak && s.Pts[0] >= 4 && s.Pts[0] == s.Pts[1] {
			s.Pts = [2]int{3, 3} // back to deuce
		}
		return WonPoint
	}
	wasTieBreak, points := s.TieBreak, s.Pts
	s.Pts = [2]int{}
	s.Games[team]++
	s.GameNo++
	n := s.Format.Games
	if !wasTieBreak && (s.Games[team] < n || s.Games[team] < s.Games[other]+2) {
		s.TieBreak = s.Games == [2]int{n, n}
		return WonGame
	}
	if n == 0 {
		s.Sets = append(s.Sets, points)
	} else {
		s.Sets = append(s.Sets, s.Games)
	}
	s.Games = [2]int{}
	s.TieBreak = n == 0
	if s.SetsWon(team) >= s.Format.Sets {
		s.Winner = team
		return WonMatch
	}
	return WonSet
}

// ServeTurn is the index into the serving rotation for the next point.
func (s *Score) ServeTurn() int {
	if s.TieBreak {
		return s.GameNo + (s.Pts[0]+s.Pts[1]+1)/2
	}
	return s.GameNo
}

// DeuceSide is true when the next point is served from the right.
func (s *Score) DeuceSide() bool { return (s.Pts[0]+s.Pts[1])%2 == 0 }
func (s *Score) IsDeuce() bool   { return !s.TieBreak && s.Pts == [2]int{3, 3} }

func (s *Score) PointsText(team int) string {
	a, b := s.Pts[team], s.Pts[1-team]
	switch {
	case s.TieBreak:
		return strconv.Itoa(a)
	case a >= 4 && a > b:
		return "AD"
	case b >= 4 && b > a:
		return "-"
	}
	return [4]string{"0", "15", "30", "40"}[min(a, 3)]
}

// Stake is what the team would win by taking the next point.
func (s *Score) Stake(team int) Won {
	c := *s
	c.Sets = append([][2]int(nil), s.Sets...)
	return c.Point(team)
}
