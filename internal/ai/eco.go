package ai

import (
	"math/rand"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// EcoEntry is one compact opening line. Moves are UCI from the initial
// position; the first four FEN fields of every reached position form the
// lookup key so transpositions converge on the same ECO name.
type EcoEntry struct {
	Code   string
	Name   string
	Moves  []string
	Weight int
}

func eco(code, name, moves string) EcoEntry {
	return EcoEntry{Code: code, Name: name, Moves: strings.Fields(moves), Weight: 3}
}

// EcoLines is an embedded, dependency-free selection of major ECO lines
// covering the most common tournament openings and sharp gambits.
var EcoLines = []EcoEntry{
	// --- A: unusual / flank openings -------------------------------------
	eco("A00", "Irregular Opening", "b1c3 d7d5 d2d4 g8f6"),
	eco("A01", "English, Larsen Opening", "b2b3 d7d5 c1b2 e7e5"),
	eco("A02", "Bird Opening", "f2f4 d7d5 g1f3 g8f6"),
	eco("A03", "Bird, From Gambit", "f2f4 e7e5 f4e5 b8c6"),
	eco("A04", "Reti Opening", "g1f3 d7d5 g2g3 g8f6 f1g2"),
	eco("A05", "Reti, King's Indian Attack", "g1f3 g8f6 g2g3 g7g6 f1g2 f8g7 e1g1"),
	eco("A06", "Reti, Old Indian", "g1f3 d7d5 d2d4 c7c6"),
	eco("A07", "Reti, Barcza", "g1f3 d7d5 g2g3 c7c6 f1g2 g8f6 e1g1"),
	eco("A08", "Reti, King's Indian Attack", "g1f3 d7d5 g2g3 e7e5 f1g2 b8c6 d2d3"),
	eco("A09", "Reti, Reti Gambit", "g1f3 d7d5 c2c4 d5c4"),
	eco("A10", "English Opening", "c2c4 e7e5"),
	eco("A11", "English, Caro-Kann System", "c2c4 c7c6 g1f3 d7d5"),
	eco("A12", "English, Bogo-Indian", "c2c4 g8f6 b1c3 e7e6 g1f3 f8b4"),
	eco("A13", "English, Agincourt", "c2c4 e7e6 g1f3 d7d5 g2g3 g8f6 f1g2"),
	eco("A14", "English, Agincourt", "c2c4 g8f6 g1f3 e7e6 g2g3 d7d5 f1g2"),
	eco("A15", "English, Anglo-Indian", "c2c4 g8f6 b1c3 e7e5"),
	eco("A16", "English, Anglo-Indian", "c2c4 g8f6 b1c3 g7g6 g2g3 f8g7"),
	eco("A17", "English, Anglo-Indian", "c2c4 g8f6 b1c3 e7e6 e2e4"),
	eco("A18", "English, Mikenas-Carls", "c2c4 g8f6 b1c3 e7e6 e2e4 d7d5"),
	eco("A19", "English, Mikenas-Carls", "c2c4 g8f6 b1c3 e7e6 e2e4 d7d5 c4d5"),
	eco("A20", "English, Two Knights", "c2c4 e7e5 b1c3 g8f6"),
	eco("A21", "English, Three Knights", "c2c4 e7e5 b1c3 b8c6 g1f3"),
	eco("A22", "English, Three Knights", "c2c4 e7e5 b1c3 g8f6 g2g3"),
	eco("A23", "English, Bremen System", "c2c4 e7e5 b1c3 g8f6 g2g3 g7g6 f1g2"),
	eco("A24", "English, Bremen System", "c2c4 e7e5 b1c3 g8f6 g2g3 g7g6 f1g2 f8g7"),
	eco("A25", "English, Sicilian System", "c2c4 e7e5 b1c3 b8c6 g2g3 g7g6 f1g2"),
	eco("A26", "English, Sicilian System", "c2c4 e7e5 b1c3 b8c6 g2g3 g7g6 f1g2 f8g7 d2d3"),
	eco("A27", "English, Three Knights", "c2c4 e7e5 b1c3 g8f6 g1f3 b8c6"),
	eco("A28", "English, Four Knights", "c2c4 e7e5 b1c3 g8f6 g1f3 b8c6 g2g3"),
	eco("A29", "English, Four Knights", "c2c4 e7e5 b1c3 g8f6 g1f3 b8c6 g2g3 d7d5"),
	eco("A30", "English, Symmetrical", "c2c4 c7c5"),
	eco("A31", "English, Symmetrical", "c2c4 c7c5 g1f3 g8f6 d2d4"),
	eco("A32", "English, Symmetrical", "c2c4 c7c5 g1f3 g8f6 d2d4 c5d4 f3d4"),
	eco("A33", "English, Symmetrical", "c2c4 c7c5 b1c3 g8f6 g1f3 b8c6"),
	eco("A34", "English, Symmetrical", "c2c4 c7c5 b1c3 b8c6 g1f3 g8f6"),
	eco("A35", "English, Symmetrical", "c2c4 c7c5 b1c3 b8c6 g2g3 g7g6 f1g2"),
	eco("A36", "English, Symmetrical", "c2c4 c7c5 b1c3 b8c6 g2g3 g7g6 f1g2 f8g7"),
	eco("A37", "English, Symmetrical", "c2c4 c7c5 b1c3 g8f6 g2g3 g7g6 f1g2"),
	eco("A38", "English, Symmetrical", "c2c4 c7c5 b1c3 g8f6 g2g3 g7g6 f1g2 f8g7"),
	eco("A39", "English, Symmetrical", "c2c4 c7c5 b1c3 g8f6 g2g3 g7g6 f1g2 f8g7 h2h3"),
	eco("A40", "Queen's Pawn Opening", "d2d4 g8f6 c2c4"),
	eco("A41", "Modern Defense", "d2d4 g7g6 c2c4 f8g7 b1c3"),
	eco("A42", "Modern Defense", "d2d4 g7g6 c2c4 f8g7 b1c3 d7d5"),
	eco("A43", "Old Indian Defense", "d2d4 g8f6 c2c4 d7d6"),
	eco("A44", "Old Indian Defense", "d2d4 c7c5 d4d5 e7e5"),
	eco("A45", "Indian Game", "d2d4 g8f6 c1g5"),
	eco("A46", "Indian Game", "d2d4 g8f6 g1f3 e7e6"),
	eco("A47", "Indian, Leszek System", "d2d4 g8f6 g1f3 b7b6"),
	eco("A48", "King's Indian, East Indian", "d2d4 g8f6 g1f3 g7g6 c1f4"),
	eco("A49", "King's Indian, East Indian", "d2d4 g8f6 g1f3 g7g6 g2g3 f8g7"),
	eco("A50", "Indian Game", "d2d4 e7e6 c2c4 g8f6"),
	eco("A51", "Budapest Gambit", "d2d4 g8f6 c2c4 e7e5 d4e5"),
	eco("A52", "Budapest Gambit", "d2d4 g8f6 c2c4 e7e5 d4e5 f6g4"),
	eco("A53", "Old Indian Defense", "d2d4 g8f6 c2c4 d7d6 b1c3"),
	eco("A54", "Old Indian Defense", "d2d4 g8f6 c2c4 d7d6 b1c3 e7e5"),
	eco("A55", "Old Indian Defense", "d2d4 g8f6 c2c4 d7d6 b1c3 b8d7"),
	eco("A56", "Benoni Defense", "d2d4 g8f6 c2c4 c7c5 d4d5"),
	eco("A57", "Benoni, Janowski", "d2d4 g8f6 c2c4 c7c5 d4d5 b7b5"),
	eco("A58", "Benoni, Janowski", "d2d4 g8f6 c2c4 c7c5 d4d5 b7b5 c4b5"),
	eco("A59", "Benoni, Janowski", "d2d4 g8f6 c2c4 c7c5 d4d5 b7b5 c4b5 a7a6"),
	eco("A60", "Benoni Defense", "d2d4 g8f6 c2c4 c7c5 d4d5 e7e6"),
	eco("A61", "Benoni Defense", "d2d4 g8f6 c2c4 c7c5 d4d5 g7g6"),
	eco("A62", "Benoni Defense", "d2d4 g8f6 c2c4 c7c5 d4d5 g7g6 g2g3 f8g7"),
	eco("A63", "Benoni Defense", "d2d4 g8f6 c2c4 c7c5 d4d5 g7g6 g2g3 f8g7 f1g2"),
	eco("A64", "Benoni Defense", "d2d4 g8f6 c2c4 c7c5 d4d5 g7g6 b1c3 f8g7"),
	eco("A65", "Benoni Defense", "d2d4 g8f6 c2c4 c7c5 d4d5 e7e6 b1c3 e6d5"),
	eco("A66", "Benoni Defense", "d2d4 g8f6 c2c4 c7c5 d4d5 e7e6 b1c3 e6d5 c4d5"),
	eco("A67", "Benoni, Taimanov", "d2d4 g8f6 c2c4 c7c5 d4d5 e7e6 b1c3 g7g6"),
	eco("A68", "Benoni, Four Pawns", "d2d4 g8f6 c2c4 c7c5 d4d5 g7g6 e2e4 f8g7"),
	eco("A69", "Benoni, Four Pawns", "d2d4 g8f6 c2c4 c7c5 d4d5 g7g6 e2e4 f8g7 f2f4"),
	eco("A70", "Averbakh King's Indian", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 e2e4 d7d6 c1g5"),
	eco("A71", "Averbakh King's Indian", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 e2e4 d7d6 c1g5 c7c6"),
	eco("A72", "Averbakh King's Indian", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 e2e4 d7d6 c1g5 b8d7"),
	eco("A73", "Averbakh King's Indian", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 e2e4 d7d6 c1g5 e8g8"),
	eco("A74", "King's Indian, Classical", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 e2e4 d7d6 g1f3"),
	eco("A75", "King's Indian, Classical", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 e2e4 d7d6 g1f3 e8g8"),
	eco("A76", "King's Indian", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 g2g3 e8g8 f1g2 d7d6"),
	eco("A77", "King's Indian", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 g2g3 e8g8 f1g2 b8c6"),
	eco("A78", "King's Indian", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 g2g3 e8g8 f1g2 d7d5"),
	eco("A79", "King's Indian", "d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 g2g3 e8g8 f1g2 c7c5"),
	eco("A80", "Dutch Defense", "d2d4 f7f5"),
	eco("A81", "Dutch Defense", "d2d4 f7f5 g2g3 g8f6 f1g2 e7e6"),
	eco("A82", "Dutch, Staunton Gambit", "d2d4 f7f5 e2e4 f5e4"),
	eco("A83", "Dutch, Staunton Gambit", "d2d4 f7f5 e2e4 f5e4 b1c3 g8f6 c1g5"),
	eco("A84", "Dutch Defense", "d2d4 f7f5 c2c4 g8f6"),
	eco("A85", "Dutch Defense", "d2d4 f7f5 c2c4 g8f6 b1c3 e7e6"),
	eco("A86", "Dutch Defense", "d2d4 f7f5 c2c4 g8f6 g2g3 e7e6 f1g2"),
	eco("A87", "Dutch, Leningrad", "d2d4 f7f5 c2c4 g8f6 g2g3 g7g6 f1g2 f8g7"),
	eco("A88", "Dutch, Leningrad", "d2d4 f7f5 c2c4 g8f6 g2g3 g7g6 f1g2 f8g7 b1c3"),
	eco("A89", "Dutch, Leningrad", "d2d4 f7f5 c2c4 g8f6 g2g3 g7g6 f1g2 f8g7 b1c3 d7d5"),
	eco("A90", "Dutch, Classical", "d2d4 f7f5 c2c4 g8f6 g2g3 e7e6 f1g2 f8e7"),
	eco("A91", "Dutch, Classical", "d2d4 f7f5 c2c4 g8f6 g2g3 e7e6 f1g2 f8e7 b1c3"),
	eco("A92", "Dutch, Classical", "d2d4 f7f5 c2c4 g8f6 g2g3 e7e6 f1g2 f8e7 g1f3"),
	eco("A93", "Dutch, Stonewall", "d2d4 f7f5 c2c4 g8f6 g2g3 e7e6 f1g2 d7d5"),
	eco("A94", "Dutch, Stonewall", "d2d4 f7f5 c2c4 g8f6 g2g3 e7e6 f1g2 d7d5 b1c3"),
	eco("A95", "Dutch, Stonewall", "d2d4 f7f5 c2c4 g8f6 g2g3 e7e6 f1g2 d7d5 b1c3 c7c6"),
	eco("A96", "Dutch, Classical", "d2d4 f7f5 c2c4 g8f6 b1c3 e7e6 g2g3 f8e7"),
	eco("A97", "Dutch, Classical", "d2d4 f7f5 c2c4 g8f6 b1c3 e7e6 g2g3 f8e7 f1g2 e8g8"),
	eco("A98", "Dutch, Classical", "d2d4 f7f5 c2c4 g8f6 b1c3 e7e6 g2g3 f8e7 f1g2 e8g8 g1f3"),
	eco("A99", "Dutch, Classical", "d2d4 f7f5 c2c4 g8f6 b1c3 e7e6 g2g3 f8e7 f1g2 e8g8 g1f3 d7d6"),

	// --- B: semi-open games ----------------------------------------------
	eco("B00", "King's Pawn Opening", "e2e4 b8c6"),
	eco("B01", "Scandinavian Defense", "e2e4 d7d5 e4d5"),
	eco("B02", "Scandinavian Defense", "e2e4 d7d5 e4d5 d8d5"),
	eco("B03", "Scandinavian, Mieses-Kotroc", "e2e4 d7d5 e4d5 g8f6"),
	eco("B04", "Scandinavian, Modern", "e2e4 d7d5 e4d5 g8f6 d2d4"),
	eco("B05", "Scandinavian, Modern", "e2e4 d7d5 e4d5 g8f6 d2d4 f6d5"),
	eco("B06", "Modern Defense", "e2e4 g7g6 d2d4 f8g7"),
	eco("B07", "Pirc Defense", "e2e4 d7d6 d2d4 g8f6"),
	eco("B08", "Pirc, Classical", "e2e4 d7d6 d2d4 g8f6 b1c3 g7g6"),
	eco("B09", "Pirc, Austrian Attack", "e2e4 d7d6 d2d4 g8f6 b1c3 g7g6 f2f4"),
	eco("B10", "Caro-Kann Defense", "e2e4 c7c6"),
	eco("B11", "Caro-Kann, Two Knights", "e2e4 c7c6 b1c3 d7d5"),
	eco("B12", "Caro-Kann, Advance", "e2e4 c7c6 d2d4 d7d5 e4e5"),
	eco("B13", "Caro-Kann, Exchange", "e2e4 c7c6 d2d4 d7d5 e4d5"),
	eco("B14", "Caro-Kann, Exchange", "e2e4 c7c6 d2d4 d7d5 e4d5 c6d5"),
	eco("B15", "Caro-Kann, Classical", "e2e4 c7c6 d2d4 d7d5 b1c3"),
	eco("B16", "Caro-Kann, Classical", "e2e4 c7c6 d2d4 d7d5 b1c3 d5e4"),
	eco("B17", "Caro-Kann, Classical", "e2e4 c7c6 d2d4 d7d5 b1c3 c8f5"),
	eco("B18", "Caro-Kann, Classical", "e2e4 c7c6 d2d4 d7d5 b1c3 c8f5 c1g5"),
	eco("B19", "Caro-Kann, Classical", "e2e4 c7c6 d2d4 d7d5 b1c3 c8f5 c1g5 h7h6"),
	eco("B20", "Sicilian Defense", "e2e4 c7c5"),
	eco("B21", "Sicilian, Grand Prix Attack", "e2e4 c7c5 f2f4"),
	eco("B22", "Sicilian, Alapin", "e2e4 c7c5 c2c3"),
	eco("B23", "Sicilian, Closed", "e2e4 c7c5 b1c3"),
	eco("B24", "Sicilian, Closed", "e2e4 c7c5 b1c3 b8c6 g2g3"),
	eco("B25", "Sicilian, Closed", "e2e4 c7c5 b1c3 b8c6 g2g3 g7g6 f1g2 f8g7"),
	eco("B26", "Sicilian, Closed", "e2e4 c7c5 b1c3 b8c6 g2g3 g7g6 f1g2 f8g7 d2d3"),
	eco("B27", "Sicilian, Hungarian Variation", "e2e4 c7c5 g1f3"),
	eco("B28", "Sicilian, Hungarian Variation", "e2e4 c7c5 g1f3 e7e6"),
	eco("B30", "Sicilian, 2...Nc6", "e2e4 c7c5 g1f3 b8c6"),
	eco("B31", "Sicilian, Rossolimo", "e2e4 c7c5 g1f3 b8c6 f1b5"),
	eco("B32", "Sicilian, 2...Nc6 3.d4", "e2e4 c7c5 g1f3 b8c6 d2d4"),
	eco("B33", "Sicilian, Lasker-Pelikan", "e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4"),
	eco("B34", "Sicilian, Accelerated Dragon", "e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4 g7g6"),
	eco("B35", "Sicilian, Accelerated Dragon", "e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4 g7g6 b1c3 f8g7"),
	eco("B36", "Sicilian, Maroczy Bind", "e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4 g7g6 c2c4"),
	eco("B37", "Sicilian, Accelerated Dragon", "e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4 g7g6 g2g3"),
	eco("B38", "Sicilian, Accelerated Dragon", "e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4 g7g6 g2g3 f8g7 f1g2"),
	eco("B39", "Sicilian, Accelerated Dragon", "e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4 g7g6 g2g3 f8g7 f1g2 g8f6"),
	eco("B40", "Sicilian, 2...e6", "e2e4 c7c5 g1f3 e7e6"),
	eco("B41", "Sicilian, Kan", "e2e4 c7c5 g1f3 e7e6 d2d4"),
	eco("B42", "Sicilian, Kan", "e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4"),
	eco("B43", "Sicilian, Kan", "e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4 a7a6"),
	eco("B44", "Sicilian, Kan", "e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4 b8c6"),
	eco("B45", "Sicilian, Kan", "e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4 b8c6 b1c3"),
	eco("B46", "Sicilian, Taimanov", "e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4 b8c6 b1c3 a7a6"),
	eco("B47", "Sicilian, Taimanov", "e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4 b8c6 b1c3 d7d6"),
	eco("B48", "Sicilian, Taimanov", "e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4 b8c6 b1c3 f8b4"),
	eco("B49", "Sicilian, Taimanov", "e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4 b8c6 b1c3 f8b4 c1d2"),
	eco("B50", "Sicilian, 2...d6", "e2e4 c7c5 g1f3 d7d6"),
	eco("B51", "Sicilian, Moscow", "e2e4 c7c5 g1f3 d7d6 f1b5"),
	eco("B52", "Sicilian, Moscow", "e2e4 c7c5 g1f3 d7d6 f1b5 b8d7"),
	eco("B53", "Sicilian, 2...d6", "e2e4 c7c5 g1f3 d7d6 d2d4"),
	eco("B54", "Sicilian, 2...d6", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4"),
	eco("B55", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6"),
	eco("B56", "Sicilian, Classical", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3"),
	eco("B57", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6"),
	eco("B58", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1e2"),
	eco("B59", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1e2 f8e7"),
	eco("B60", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6"),
	eco("B61", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 f1e2"),
	eco("B62", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 g2g3"),
	eco("B63", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5"),
	eco("B64", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5 e7e6"),
	eco("B65", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5 e7e6 f2f4"),
	eco("B66", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5 e7e6 d1d2"),
	eco("B67", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5 e7e6 d1d2"),
	eco("B68", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5 e7e6 d1d2 f8e7"),
	eco("B69", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5 e7e6 d1d2 f8e7"),
	eco("B70", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6"),
	eco("B71", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 f1e2"),
	eco("B72", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 g2g3"),
	eco("B73", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 g2g3 f8g7 f1g2"),
	eco("B74", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 g2g3 f8g7 f1g2 h7h6"),
	eco("B75", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 g2g3 f8g7 f1g2 e8g8"),
	eco("B76", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 g2g3 f8g7 f1g2 e8g8 e1g1"),
	eco("B77", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 f1e2 f8g7 e1g1"),
	eco("B78", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 f1e2 f8g7 e1g1 h7h6"),
	eco("B79", "Sicilian, Dragon", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 g7g6 f1e2 f8g7 e1g1 h7h6 c1e3"),
	eco("B80", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6"),
	eco("B81", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 g2g3"),
	eco("B82", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f2f4"),
	eco("B83", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1e2"),
	eco("B84", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1e2 f8e7"),
	eco("B85", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1e2 f8e7 e1g1"),
	eco("B86", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1e2 f8e7 e1g1 h7h6"),
	eco("B87", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1c4"),
	eco("B88", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1c4 b8c6"),
	eco("B89", "Sicilian, Scheveningen", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e6 f1c4 b8c6 c1e3"),
	eco("B90", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1e3"),
	eco("B91", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 g2g3"),
	eco("B92", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 f1e2 e7e5"),
	eco("B93", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 f2f4"),
	eco("B94", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5 b8d7"),
	eco("B95", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 c1g5 b8d7 f2f4"),
	eco("B96", "Sicilian, Najdorf", "e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6 g2g3"),

	// --- C: open games / French / Spanish --------------------------------
	eco("C00", "French Defense", "e2e4 e7e6"),
	eco("C01", "French, Exchange", "e2e4 e7e6 d2d4 d7d5 e4d5"),
	eco("C02", "French, Advance", "e2e4 e7e6 d2d4 d7d5 e4e5"),
	eco("C03", "French, Tarrasch", "e2e4 e7e6 d2d4 d7d5 b1d2"),
	eco("C04", "French, Tarrasch", "e2e4 e7e6 d2d4 d7d5 b1d2 b8c6"),
	eco("C05", "French, Tarrasch", "e2e4 e7e6 d2d4 d7d5 b1d2 g8f6"),
	eco("C06", "French, Tarrasch", "e2e4 e7e6 d2d4 d7d5 b1d2 c7c5"),
	eco("C07", "French, Paulsen", "e2e4 e7e6 d2d4 d7d5 b1c3"),
	eco("C08", "French, Paulsen", "e2e4 e7e6 d2d4 d7d5 b1c3 c7c5"),
	eco("C09", "French, Paulsen", "e2e4 e7e6 d2d4 d7d5 b1c3 c7c5 e4d5"),
	eco("C10", "French, Rubinstein", "e2e4 e7e6 d2d4 d7d5 b1c3 d5e4"),
	eco("C11", "French, Rubinstein", "e2e4 e7e6 d2d4 d7d5 b1c3 g8f6"),
	eco("C12", "French, MacCutcheon", "e2e4 e7e6 d2d4 d7d5 b1c3 f8b4"),
	eco("C13", "French, MacCutcheon", "e2e4 e7e6 d2d4 d7d5 b1c3 f8b4 e4e5"),
	eco("C14", "French, Classical", "e2e4 e7e6 d2d4 d7d5 b1c3 g8f6 c1g5"),
	eco("C15", "French, Winawer", "e2e4 e7e6 d2d4 d7d5 b1c3 f8b4"),
	eco("C16", "French, Winawer", "e2e4 e7e6 d2d4 d7d5 b1c3 f8b4 e4e5"),
	eco("C17", "French, Winawer", "e2e4 e7e6 d2d4 d7d5 b1c3 f8b4 e4e5 c7c5"),
	eco("C18", "French, Winawer", "e2e4 e7e6 d2d4 d7d5 b1c3 f8b4 e4e5 c7c5 a2a3"),
	eco("C19", "French, Winawer", "e2e4 e7e6 d2d4 d7d5 b1c3 f8b4 e4e5 c7c5 a2a3 b4c3"),
	eco("C20", "King's Pawn Game", "e2e4 e7e5"),
	eco("C21", "Center Game", "e2e4 e7e5 d2d4"),
	eco("C22", "Center Game", "e2e4 e7e5 d2d4 e5d4 d1d4"),
	eco("C23", "Bishop's Opening", "e2e4 e7e5 f1c4"),
	eco("C24", "Bishop's Opening", "e2e4 e7e5 f1c4 g8f6"),
	eco("C25", "Vienna Game", "e2e4 e7e5 b1c3"),
	eco("C26", "Vienna Game", "e2e4 e7e5 b1c3 g8f6"),
	eco("C27", "Vienna, Frankenstein-Dracula", "e2e4 e7e5 b1c3 g8f6 f1c4 f6e4"),
	eco("C28", "Vienna Game", "e2e4 e7e5 b1c3 b8c6 f1c4"),
	eco("C29", "Vienna, Breyer", "e2e4 e7e5 b1c3 g8f6 f2f4"),
	eco("C30", "King's Gambit", "e2e4 e7e5 f2f4"),
	eco("C31", "King's Gambit Declined", "e2e4 e7e5 f2f4 f8c5"),
	eco("C32", "King's Gambit Declined", "e2e4 e7e5 f2f4 f8c5 g1f3 d7d6"),
	eco("C33", "King's Gambit Accepted", "e2e4 e7e5 f2f4 e5f4"),
	eco("C34", "King's Gambit Accepted", "e2e4 e7e5 f2f4 e5f4 g1f3"),
	eco("C35", "King's Gambit Accepted", "e2e4 e7e5 f2f4 e5f4 g1f3 g7g5"),
	eco("C36", "King's Gambit Accepted", "e2e4 e7e5 f2f4 e5f4 g1f3 d7d5"),
	eco("C37", "King's Gambit Accepted", "e2e4 e7e5 f2f4 e5f4 g1f3 g7g5 h2h4"),
	eco("C38", "King's Gambit Accepted", "e2e4 e7e5 f2f4 e5f4 f1c4"),
	eco("C39", "King's Gambit Accepted", "e2e4 e7e5 f2f4 e5f4 g1f3 g7g5 h2h4 g5g4 f3g5"),
	eco("C40", "King's Knight Opening", "e2e4 e7e5 g1f3"),
	eco("C41", "Philidor Defense", "e2e4 e7e5 g1f3 d7d6"),
	eco("C42", "Petrov Defense", "e2e4 e7e5 g1f3 g8f6"),
	eco("C43", "Petrov Defense", "e2e4 e7e5 g1f3 g8f6 d2d4"),
	eco("C44", "King's Knight Opening", "e2e4 e7e5 g1f3 b8c6"),
	eco("C45", "Scotch Game", "e2e4 e7e5 g1f3 b8c6 d2d4"),
	eco("C46", "Three Knights Game", "e2e4 e7e5 g1f3 b8c6 b1c3"),
	eco("C47", "Four Knights Game", "e2e4 e7e5 g1f3 b8c6 b1c3 g8f6"),
	eco("C48", "Four Knights, Spanish", "e2e4 e7e5 g1f3 b8c6 b1c3 g8f6 f1b5"),
	eco("C49", "Four Knights, Spanish", "e2e4 e7e5 g1f3 b8c6 b1c3 g8f6 f1b5 f8b4"),
	eco("C50", "Italian Game", "e2e4 e7e5 g1f3 b8c6 f1c4"),
	eco("C51", "Italian, Evans Gambit", "e2e4 e7e5 g1f3 b8c6 f1c4 f8c5 b2b4"),
	eco("C52", "Italian, Evans Gambit", "e2e4 e7e5 g1f3 b8c6 f1c4 f8c5 b2b4 c5b4"),
	eco("C53", "Italian, Giuoco Piano", "e2e4 e7e5 g1f3 b8c6 f1c4 f8c5"),
	eco("C54", "Italian, Giuoco Piano", "e2e4 e7e5 g1f3 b8c6 f1c4 f8c5 c2c3"),
	eco("C55", "Italian, Two Knights", "e2e4 e7e5 g1f3 b8c6 f1c4 g8f6"),
	eco("C56", "Italian, Two Knights", "e2e4 e7e5 g1f3 b8c6 f1c4 g8f6 d2d4"),
	eco("C57", "Italian, Two Knights", "e2e4 e7e5 g1f3 b8c6 f1c4 g8f6 f3g5 d7d5"),
	eco("C58", "Italian, Two Knights", "e2e4 e7e5 g1f3 b8c6 f1c4 g8f6 e1g1"),
	eco("C59", "Italian, Two Knights", "e2e4 e7e5 g1f3 b8c6 f1c4 g8f6 d2d4 e5d4"),
	eco("C60", "Ruy Lopez", "e2e4 e7e5 g1f3 b8c6 f1b5"),
	eco("C61", "Ruy Lopez, Bird", "e2e4 e7e5 g1f3 b8c6 f1b5 c6d4"),
	eco("C62", "Ruy Lopez, Steinitz", "e2e4 e7e5 g1f3 b8c6 f1b5 d7d6"),
	eco("C63", "Ruy Lopez, Schliemann", "e2e4 e7e5 g1f3 b8c6 f1b5 f7f5"),
	eco("C64", "Ruy Lopez, Classical", "e2e4 e7e5 g1f3 b8c6 f1b5 f8c5"),
	eco("C65", "Ruy Lopez, Berlin", "e2e4 e7e5 g1f3 b8c6 f1b5 g8f6"),
	eco("C66", "Ruy Lopez, Berlin", "e2e4 e7e5 g1f3 b8c6 f1b5 g8f6 e1g1"),
	eco("C67", "Ruy Lopez, Berlin", "e2e4 e7e5 g1f3 b8c6 f1b5 g8f6 e1g1 f6e4"),
	eco("C68", "Ruy Lopez, Berlin Exchange", "e2e4 e7e5 g1f3 b8c6 f1b5 g8f6 b5c6 d7c6"),
	eco("C69", "Ruy Lopez, Berlin Exchange", "e2e4 e7e5 g1f3 b8c6 f1b5 g8f6 b5c6 d7c6"),
	eco("C70", "Ruy Lopez, Modern Steinitz", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6"),
	eco("C71", "Ruy Lopez, Modern Steinitz", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 d7d6"),
	eco("C72", "Ruy Lopez, Modern Steinitz", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6"),
	eco("C73", "Ruy Lopez, Modern Steinitz", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1"),
	eco("C74", "Ruy Lopez, Modern Steinitz", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7"),
	eco("C75", "Ruy Lopez, Modern Steinitz", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 d2d3"),
	eco("C76", "Ruy Lopez, Modern Steinitz", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 g7g6"),
	eco("C77", "Ruy Lopez, Morphy", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6"),
	eco("C78", "Ruy Lopez, Morphy", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1"),
	eco("C79", "Ruy Lopez, Morphy", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 d7d6"),
	eco("C80", "Ruy Lopez, Open", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f6e4"),
	eco("C81", "Ruy Lopez, Open", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f6e4 d2d4"),
	eco("C82", "Ruy Lopez, Open", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f6e4 d2d4 b7b5"),
	eco("C83", "Ruy Lopez, Open", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f6e4 d2d4 b7b5 a4b3"),
	eco("C84", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7"),
	eco("C85", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 b1c3"),
	eco("C86", "Ruy Lopez, Worrall Attack", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 d1e2"),
	eco("C87", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 d7d6"),
	eco("C88", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 d7d6 f1e1"),
	eco("C89", "Ruy Lopez, Marshall", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 d7d6 f1e1 b7b5"),
	eco("C90", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 b7b5"),
	eco("C91", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6"),
	eco("C92", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6 c2c3"),
	eco("C93", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6 c2c3 e8g8"),
	eco("C94", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6 c2c3 e8g8 h2h3"),
	eco("C95", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6 d2d4"),
	eco("C96", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6 d2d3"),
	eco("C97", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6 d2d3 e8g8"),
	eco("C98", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6 d2d3 e8g8 b1c3"),
	eco("C99", "Ruy Lopez, Closed", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 d7d6 d2d3 e8g8 b1c3 h7h6"),
}

// EcoOpening is the compact metadata attached to game snapshots.
type EcoOpening struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type ecoMove struct {
	move   chess.Move
	weight int
}

type ecoNode struct {
	opening EcoOpening
	moves   []ecoMove
}

var (
	ecoMu    sync.RWMutex
	ecoIndex = make(map[string]ecoNode)
	ecoRand  = rand.New(rand.NewSource(time.Now().UnixNano()))
	ecoOnce  sync.Once
)

// openingKey keeps only the first four FEN fields (board, side, castling, EP)
// so transpositions map to the same opening name.
func openingKey(fen string) string {
	fields := strings.Fields(fen)
	if len(fields) < 4 {
		return ""
	}
	return fields[0] + "|" + fields[1] + "|" + fields[2] + "|" + fields[3]
}

func buildEcoIndex() {
	for _, line := range EcoLines {
		p := chess.NewGame()
		for ply, uci := range line.Moves {
			key := openingKey(p.FEN())
			mv, ok := findUCIMove(&p, uci)
			if !ok {
				break
			}
			node := ecoIndex[key]
			if ply >= 3 && node.opening.Code == "" {
				node.opening = EcoOpening{Code: line.Code, Name: line.Name}
			}
			merged := false
			for i := range node.moves {
				if node.moves[i].move == mv {
					node.moves[i].weight += line.Weight
					merged = true
					break
				}
			}
			if !merged {
				node.moves = append(node.moves, ecoMove{move: mv, weight: line.Weight})
			}
			ecoIndex[key] = node
			chess.MakeMove(&p, mv)
		}
	}
}

func ensureEco() {
	ecoOnce.Do(buildEcoIndex)
}

// LookupOpening returns the ECO code/name for a FEN, if known. The book only
// describes standard chess, so variant FENs are rejected.
func LookupOpening(fen string) (EcoOpening, bool) {
	fields := strings.Fields(fen)
	if len(fields) >= 7 || (len(fields) > 2 && strings.ContainsAny(fields[2], "ABCDEFGHabcdefgh")) {
		return EcoOpening{}, false
	}
	if p, err := chess.FromFEN(fen); err == nil && p.Variant != "" && p.Variant != string(chess.VariantStandard) {
		return EcoOpening{}, false
	}
	ensureEco()
	key := openingKey(fen)
	if key == "" {
		return EcoOpening{}, false
	}
	ecoMu.RLock()
	node, ok := ecoIndex[key]
	ecoMu.RUnlock()
	return node.opening, ok && node.opening.Code != ""
}

// OpeningMove returns a weighted main-line reply and its opening metadata.
// It is intended for instant replies during the first 8-10 plies.
func OpeningMove(pos chess.Position, ply int) (chess.Move, EcoOpening, bool) {
	// The book describes standard chess openings only. All non-standard
	// variants (Chess960, Three-Check, KOTH, Atomic) have different semantics.
	if pos.Variant != "" && pos.Variant != string(chess.VariantStandard) {
		return chess.Move{}, EcoOpening{}, false
	}
	if ply > 10 {
		return chess.Move{}, EcoOpening{}, false
	}
	ensureEco()
	ecoMu.RLock()
	node, ok := ecoIndex[openingKey(pos.FEN())]
	ecoMu.RUnlock()
	if !ok || len(node.moves) == 0 {
		return chess.Move{}, node.opening, false
	}
	total := 0
	for _, c := range node.moves {
		total += c.weight
	}
	ecoMu.Lock()
	pick := ecoRand.Intn(total)
	ecoMu.Unlock()
	for _, c := range node.moves {
		pick -= c.weight
		if pick < 0 {
			return c.move, node.opening, true
		}
	}
	return node.moves[len(node.moves)-1].move, node.opening, true
}

type EcoMoveInfo struct {
	UCI    string
	SAN    string
	Code   string
	Name   string
	Weight int
}

// OpeningMoves returns known book moves from a FEN for the opening explorer.
func OpeningMoves(fen string) []EcoMoveInfo {
	// ECO lines are standard-chess only; reject variants before any index
	// lookup, matching LookupOpening and OpeningMove.
	if pos, err := chess.FromFEN(fen); err != nil || !pos.IsStandardChess() {
		return []EcoMoveInfo{}
	}
	ensureEco()
	key := openingKey(fen)
	ecoMu.RLock()
	node, ok := ecoIndex[key]
	ecoMu.RUnlock()
	if !ok {
		return []EcoMoveInfo{}
	}
	pos, err := chess.FromFEN(fen)
	if err != nil {
		return []EcoMoveInfo{}
	}
	out := make([]EcoMoveInfo, 0, len(node.moves))
	for _, c := range node.moves {
		uci := chess.SquareName(c.move.From) + chess.SquareName(c.move.To)
		if c.move.Promo != chess.Empty {
			uci += strings.ToLower(piecePromoLetter(c.move.Promo))
		}
		code, name := node.opening.Code, node.opening.Name
		if code == "" {
			for _, line := range EcoLines {
				if len(line.Moves) > 0 && line.Moves[0] == uci {
					code, name = line.Code, line.Name
					break
				}
			}
		}
		out = append(out, EcoMoveInfo{UCI: uci, SAN: chess.MoveToSAN(&pos, c.move), Code: code, Name: name, Weight: c.weight})
	}
	return out
}

func piecePromoLetter(p chess.Piece) string {
	switch p {
	case chess.Queen:
		return "q"
	case chess.Rook:
		return "r"
	case chess.Bishop:
		return "b"
	case chess.Knight:
		return "n"
	}
	return ""
}

// EcoSize exposes dataset size for diagnostics/tests.
func EcoSize() int { return len(EcoLines) }
