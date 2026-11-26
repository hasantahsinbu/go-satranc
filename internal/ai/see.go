package ai

import "go-satranc/internal/chess"

// StaticExchange evaluates a capture assuming the opponent can recapture on
// the target square. It is deliberately simple: a capture with no legal
// recapture wins the victim, otherwise it nets victim minus attacker.
func StaticExchange(p *chess.Position, m chess.Move) int {
	if !m.Flags.Has(chess.FlagCapture) && !m.Flags.Has(chess.FlagEnPassant) {
		return 0
	}
	victimPiece := chess.Pawn
	if !m.Flags.Has(chess.FlagEnPassant) && p.Board[m.To] != chess.Empty {
		victimPiece = pieceTypeOf(p.Board[m.To])
	}
	attackerPiece := pieceTypeOf(p.Board[m.From])
	if attackerPiece == chess.Empty {
		attackerPiece = chess.Pawn
	}
	gain := pieceValue(victimPiece) - pieceValue(attackerPiece)

	u := chess.MakeMove(p, m)
	recapturable := false
	for _, reply := range chess.GenerateLegalMoves(p) {
		if reply.To == m.To {
			recapturable = true
			break
		}
	}
	chess.UnmakeMove(p, m, u)
	if !recapturable {
		return pieceValue(victimPiece)
	}
	return gain
}
