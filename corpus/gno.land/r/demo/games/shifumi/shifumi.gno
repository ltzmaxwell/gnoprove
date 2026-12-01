// Package shifumi is a two-player rock-paper-scissors realm.
//
// Verified through gnoprove. Every code line below is copied VERBATIM from
// examples/quarantined/gno.land/r/demo/games/shifumi; the only additions are
// `// @` comment lines. Left out: Render and shortName (shortName calls the
// r/sys/users realm, and Render calls shortName).
//
// What is proved: every game the tree holds has each move in
// empty..scissors, between any two calls -- the bound Render relies on when
// it indexes its move tables by g.move1 and g.move2. The tree is abstracted
// by avl/objects, whose assumed contracts are this proof's premises.
package shifumi

import (
	"errors"
	"strconv"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/seqid/v0"
)

// @ use "avl/objects" game

// @ invariant for each game in games: empty <= game.move1 && game.move1 < last && empty <= game.move2 && game.move2 < last

const (
	empty = iota
	rock
	paper
	scissors
	last
)

type game struct {
	player1, player2 address // shifumi is a 2 players game
	move1, move2     int     // can be empty, rock, paper, or scissors
}

var games avl.Tree
var id seqid.ID

// @ requires held(games, keyOf(games, g)) && object(games, keyOf(games, g)) == g
// @ requires for each game in games: empty <= game.move1 && game.move1 < last && empty <= game.move2 && game.move2 < last
// @ ensures  held(games, keyOf(games, g)) && object(games, keyOf(games, g)) == g
// @ ensures  for each game in games: empty <= game.move1 && game.move1 < last && empty <= game.move2 && game.move2 < last
func (g *game) play(player address, move int) error {
	if !(move > empty && move < last) {
		return errors.New("invalid move")
	}
	if player != g.player1 && player != g.player2 {
		return errors.New("invalid player")
	}
	if player == g.player1 && g.move1 == empty {
		g.move1 = move
		return nil
	}
	if player == g.player2 && g.move2 == empty {
		g.move2 = move
		return nil
	}
	return errors.New("already played")
}

// @ requires held(games, keyOf(games, g)) && object(games, keyOf(games, g)) == g
// @ ensures  -1 <= result && result <= 2
func (g *game) winner() int {
	if g.move1 == empty || g.move2 == empty {
		return -1
	}
	if g.move1 == g.move2 {
		return 0
	}
	if g.move1 == rock && g.move2 == scissors ||
		g.move1 == paper && g.move2 == rock ||
		g.move1 == scissors && g.move2 == paper {
		return 1
	}
	return 2
}

// NewGame creates a new game where player1 is the caller and player2 the argument.
// A new game index is returned.
func NewGame(cur realm, player address) int {
	games.Set(id.Next().String(), &game{player1: cur.Previous().Address(), player2: player})
	return int(id)
}

// Play executes a move for the game at index idx, where move can be:
// 1 (rock), 2 (paper), 3 (scissors).
func Play(cur realm, idx, move int) {
	v := games.Get(seqid.ID(idx).String())
	if v == nil {
		panic("game not found")
	}
	if err := v.(*game).play(cur.Previous().Address(), move); err != nil {
		panic(err)
	}
}
