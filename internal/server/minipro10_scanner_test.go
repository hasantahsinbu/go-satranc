package server

// MINIPRO-10 regression for errors.md #44 (SA4025): classifyBoard scaled
// the 64-square background sum by `1 / 64` — integer division, i.e. 0 —
// zeroing boardMean. The mean turned out to be a dead parameter:
// robustStd never used it (it computes its own trimmed mean), so the
// live calibration was unaffected — a latent bug that would have become
// real the moment anyone wired the parameter in. The fix removes the
// dead parameter and the dead accumulation; this test pins the
// end-to-end calibration behaviour on a uniform empty board (all
// squares confidently empty), which must not change.

import (
	"testing"
)

func TestMinipro10ScannerBoardMeanCalibration(t *testing.T) {
	img := scannerBoardImage(80, 80, 640, nil)
	resp := classifyBoard(img)
	if !resp.OK {
		t.Fatalf("empty board classify failed: %+v", resp)
	}
	if len(resp.Squares) != 64 {
		t.Fatalf("squares = %d, want 64", len(resp.Squares))
	}
	for _, sq := range resp.Squares {
		if sq.Piece != "" {
			t.Fatalf("empty board square %s classified as %q", sq.Square, sq.Piece)
		}
		if sq.Confidence < 0.8 {
			t.Fatalf("square %s confidence = %.2f, want >= 0.8 (board-mean calibration broken?)", sq.Square, sq.Confidence)
		}
	}
}
