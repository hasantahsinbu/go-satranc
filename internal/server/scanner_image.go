package server

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
)

func init() {
	// Register only the three bounded formats explicitly. SVG/BMP are never
	// decoded by the server.
	image.RegisterFormat("png", "\x89PNG\r\n\x1a\n", png.Decode, png.DecodeConfig)
	image.RegisterFormat("jpeg", "\xff\xd8", jpeg.Decode, jpeg.DecodeConfig)
	image.RegisterFormat("gif", "GIF8", gif.Decode, gif.DecodeConfig)
}

// ScannerSquare is one classified cell.
type ScannerSquare struct {
	Square     string  `json:"square"`
	Piece      string  `json:"piece,omitempty"`
	Confidence float64 `json:"confidence"`
}

// ScannerResponse is the bounded classify response.
type ScannerResponse struct {
	OK            bool            `json:"ok"`
	FEN           string          `json:"fen,omitempty"`
	Width         int             `json:"width"`
	Height        int             `json:"height"`
	Confidence    float64         `json:"confidence"`
	Squares       []ScannerSquare `json:"squares"`
	Warnings      []string        `json:"warnings,omitempty"`
	SuggestedSide string          `json:"suggestedSide,omitempty"`
	Error         string          `json:"error,omitempty"`
}

// decodeScannerImage enforces dimensions/pixels before a full decode where the
// header allows it, then decodes exactly once.
func decodeScannerImage(data []byte) (image.Image, error) {
	if len(data) == 0 {
		return nil, errors.New("empty image")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("unsupported or corrupt image")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 ||
		int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
		return nil, errors.New("image dimensions or pixel count exceed the limit")
	}
	switch format {
	case "png", "jpeg", "gif":
	default:
		return nil, errors.New("unsupported image format")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("image could not be decoded")
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > 4096 || b.Dy() > 4096 ||
		int64(b.Dx())*int64(b.Dy()) > 16_000_000 {
		return nil, errors.New("decoded image exceeds the limit")
	}
	return img, nil
}

func cropBoardSquare(img image.Image) image.Image {
	b := img.Bounds()
	side := b.Dx()
	if b.Dy() < side {
		side = b.Dy()
	}
	x0 := b.Min.X + (b.Dx()-side)/2
	y0 := b.Min.Y + (b.Dy()-side)/2
	type subImager interface {
		SubImage(image.Rectangle) image.Image
	}
	if si, ok := img.(subImager); ok {
		return si.SubImage(image.Rect(x0, y0, x0+side, y0+side))
	}
	return img
}

// classifyBoard converts an image into an editable standard FEN. It is a
// heuristic: confidence is always reported and low-confidence cells carry a
// warning; the UI must allow manual correction.
func classifyBoard(img image.Image) ScannerResponse {
	out := ScannerResponse{OK: true, Width: 8, Height: 8, SuggestedSide: "white",
		Squares: make([]ScannerSquare, 0, 64)}
	board := cropBoardSquare(img)
	b := board.Bounds()
	side := b.Dx()
	if side == 0 {
		out.OK = false
		out.Error = "empty image"
		return out
	}
	cell := float64(side) / 8.0
	grid := make([][]string, 8)
	conf := make([][]float64, 8)
	totalConf := 0.0
	occupied := 0
	for rank := 0; rank < 8; rank++ {
		grid[rank] = make([]string, 8)
		conf[rank] = make([]float64, 8)
		for file := 0; file < 8; file++ {
			x0 := b.Min.X + int(float64(file)*cell)
			y0 := b.Min.Y + int(float64(rank)*cell)
			x1 := b.Min.X + int(float64(file+1)*cell)
			y1 := b.Min.Y + int(float64(rank+1)*cell)
			piece, c := classifyCell(board, x0, y0, x1, y1)
			grid[rank][file] = piece
			conf[rank][file] = c
			totalConf += c
			if piece != "" {
				occupied++
			}
			name := fmt.Sprintf("%c%d", 'a'+file, rank+1)
			sq := ScannerSquare{Square: name, Piece: piece, Confidence: math.Round(c*100) / 100}
			out.Squares = append(out.Squares, sq)
			if c < 0.45 && piece != "" {
				out.Warnings = append(out.Warnings, "Düşük güven: "+name)
			}
		}
	}
	out.FEN = gridToFEN(grid)
	out.Confidence = math.Round((totalConf/64.0)*100) / 100
	if occupied == 0 {
		out.Warnings = append(out.Warnings, "Taş bulunamadı; görsel boş bir tahta olabilir.")
	}
	return out
}

func classifyCell(img image.Image, x0, y0, x1, y1 int) (string, float64) {
	if x1 <= x0 || y1 <= y0 {
		return "", 0
	}
	// Border band estimates the square background; the inner area estimates
	// occupancy and glyph polarity.
	var borderLum, centerLum float64
	var borderN, centerN int
	var lumSum, lumSq float64
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, bb, _ := img.At(x, y).RGBA()
			l := 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(bb>>8)
			fx := float64(x-x0) / float64(x1-x0)
			fy := float64(y-y0) / float64(y1-y0)
			if fx < 0.12 || fx > 0.88 || fy < 0.12 || fy > 0.88 {
				borderLum += l
				borderN++
			} else {
				centerLum += l
				centerN++
				lumSum += l
				lumSq += l * l
			}
		}
	}
	if borderN == 0 || centerN == 0 {
		return "", 0
	}
	borderLum /= float64(borderN)
	centerLum /= float64(centerN)
	mean := lumSum / float64(centerN)
	variance := lumSq/float64(centerN) - mean*mean
	if variance < 0 {
		variance = 0
	}
	std := math.Sqrt(variance)
	delta := centerLum - borderLum
	// A piece changes the center compared with the border, or creates strong
	// internal edges. Thresholds are conservative.
	if math.Abs(delta) < 16 && std < 18 {
		return "", 0.85
	}
	pieceColor := "w"
	if delta < 0 {
		pieceColor = "b"
	}
	// Fill ratio: pixels clearly separated from the square background.
	fill := 0
	for y := int(float64(y0) + 0.2*float64(y1-y0)); y < int(float64(y0)+0.8*float64(y1-y0)); y++ {
		for x := int(float64(x0) + 0.2*float64(x1-x0)); x < int(float64(x0)+0.8*float64(x1-x0)); x++ {
			r, g, bb, _ := img.At(x, y).RGBA()
			l := 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(bb>>8)
			if math.Abs(l-borderLum) > 22 {
				fill++
			}
		}
	}
	area := math.Max(1, 0.36*float64((x1-x0)*(y1-y0)))
	ratio := float64(fill) / area
	kind := "P"
	switch {
	case ratio < 0.18:
		kind = "P"
	case ratio < 0.30:
		kind = "N"
	case ratio < 0.44:
		kind = "B"
	case ratio < 0.58:
		kind = "R"
	case ratio < 0.72:
		kind = "Q"
	default:
		kind = "K"
	}
	piece := kind
	if pieceColor == "b" {
		piece = strings.ToLower(kind)
	}
	conf := 0.5 + math.Min(0.4, ratio*0.5) - math.Min(0.2, math.Abs(delta)/500)
	if conf < 0.2 {
		conf = 0.2
	}
	return piece, conf
}

func gridToFEN(grid [][]string) string {
	rows := make([]string, 0, 8)
	for rank := 7; rank >= 0; rank-- {
		var b strings.Builder
		empty := 0
		for file := 0; file < 8; file++ {
			ch := grid[rank][file]
			if ch == "" {
				empty++
				continue
			}
			if empty > 0 {
				b.WriteString(fmt.Sprintf("%d", empty))
				empty = 0
			}
			b.WriteString(ch)
		}
		if empty > 0 {
			b.WriteString(fmt.Sprintf("%d", empty))
		}
		rows = append(rows, b.String())
	}
	return strings.Join(rows, "/") + " w - - 0 1"
}

// averageRGBA is used by tests and diagnostics.
func averageRGBA(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	return 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
}
