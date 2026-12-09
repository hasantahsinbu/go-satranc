package server

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func scannerBoardImage(offsetX, offsetY, side int, draw func(img *image.RGBA, cell int)) *image.RGBA {
	const padding = 80
	img := image.NewRGBA(image.Rect(0, 0, side+2*padding, side+2*padding))
	background := color.RGBA{72, 76, 82, 255}
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.Set(x, y, background)
		}
	}
	light := color.RGBA{224, 216, 198, 255}
	dark := color.RGBA{118, 108, 92, 255}
	for r := 0; r < 8; r++ {
		for f := 0; f < 8; f++ {
			c := light
			if (r+f)&1 == 1 {
				c = dark
			}
			for y := offsetY + r*side/8; y < offsetY+(r+1)*side/8; y++ {
				for x := offsetX + f*side/8; x < offsetX+(f+1)*side/8; x++ {
					img.Set(x, y, c)
				}
			}
		}
	}
	if draw != nil {
		draw(img, side/8)
	}
	return img
}

func TestScannerTrimsUniformBackgroundBeforeGridClassification(t *testing.T) {
	const side = 560
	img := scannerBoardImage(47, 19, side, nil)
	rect := detectBoardRect(img)
	if rect.Dx() != side || rect.Dy() != side {
		t.Fatalf("detected board %v, want %dx%d", rect, side, side)
	}
	if absInt(rect.Min.X-47) > 3 || absInt(rect.Min.Y-19) > 3 {
		t.Fatalf("detected board origin %v, want near (47,19)", rect.Min)
	}
	resp := classifyBoard(img)
	if !resp.OK {
		t.Fatalf("empty board failed: %+v", resp)
	}
	if strings.Trim(resp.FEN[:strings.IndexByte(resp.FEN, ' ')], "/0123456789") != "" {
		t.Fatalf("background was classified as pieces: %q", resp.FEN)
	}
	for _, sq := range resp.Squares {
		if sq.Piece != "" {
			t.Fatalf("empty square %s classified as %q", sq.Square, sq.Piece)
		}
	}
}

func TestScannerClassifiesDistinctSilhouettes(t *testing.T) {
	const side = 640
	img := scannerBoardImage(80, 80, side, func(img *image.RGBA, cell int) {
		center := func(file, rank int) (int, int) {
			return 80 + file*cell + cell/2, 80 + (7-rank)*cell + cell/2
		}
		// White rook a1: broad, flat, symmetric silhouette.
		cx, cy := center(0, 0)
		for y := cy - 24; y <= cy+24; y++ {
			for x := cx - 18; x <= cx+18; x++ {
				img.Set(x, y, color.RGBA{245, 245, 245, 255})
			}
		}
		for x := cx - 24; x < cx-18; x += 6 {
			for y := cy - 24; y <= cy-12; y++ {
				img.Set(x, y, color.RGBA{245, 245, 245, 255})
			}
		}
		// Black pawn d7: small round silhouette.
		cx, cy = center(3, 6)
		for y := cy - 13; y <= cy+13; y++ {
			for x := cx - 13; x <= cx+13; x++ {
				if (x-cx)*(x-cx)+(y-cy)*(y-cy) <= 13*13 {
					img.Set(x, y, color.RGBA{20, 20, 20, 255})
				}
			}
		}
		// Black king e8: central cross over a body.
		cx, cy = center(4, 7)
		for y := cy - 8; y <= cy+24; y++ {
			for x := cx - 14; x <= cx+14; x++ {
				img.Set(x, y, color.RGBA{20, 20, 20, 255})
			}
		}
		for y := cy - 26; y <= cy-8; y++ {
			for x := cx - 3; x <= cx+3; x++ {
				img.Set(x, y, color.RGBA{20, 20, 20, 255})
			}
		}
		for y := cy - 22; y <= cy-16; y++ {
			for x := cx - 10; x <= cx+10; x++ {
				img.Set(x, y, color.RGBA{20, 20, 20, 255})
			}
		}
	})
	resp := classifyBoard(img)
	if !resp.OK {
		t.Fatalf("classification failed: %+v", resp)
	}
	bySquare := map[string]ScannerSquare{}
	for _, sq := range resp.Squares {
		bySquare[sq.Square] = sq
	}
	if got := bySquare["a1"].Piece; got != "R" {
		t.Errorf("a1 rook = %q, want R (confidence %.2f)", got, bySquare["a1"].Confidence)
	}
	if got := bySquare["d7"].Piece; got != "p" {
		t.Errorf("d7 pawn = %q, want p (confidence %.2f)", got, bySquare["d7"].Confidence)
	}
	if got := bySquare["e8"].Piece; got != "k" {
		t.Errorf("e8 king = %q, want k (confidence %.2f)", got, bySquare["e8"].Confidence)
	}
	for _, square := range []string{"a1", "d7", "e8"} {
		if bySquare[square].Confidence <= 0 || bySquare[square].Confidence > 1 {
			t.Errorf("%s confidence out of range: %v", square, bySquare[square].Confidence)
		}
	}
}
