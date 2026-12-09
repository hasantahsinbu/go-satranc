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

type rgb struct{ r, g, b float64 }

func pixelRGB(c color.Color) rgb {
	r, g, b, _ := c.RGBA()
	return rgb{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
}

func (c rgb) lum() float64 { return 0.299*c.r + 0.587*c.g + 0.114*c.b }
func (c rgb) dist(o rgb) float64 {
	dr, dg, db := c.r-o.r, c.g-o.g, c.b-o.b
	return math.Sqrt(dr*dr+dg*dg+db*db) / math.Sqrt(3)
}
func (c rgb) plus(o rgb) rgb      { return rgb{c.r + o.r, c.g + o.g, c.b + o.b} }
func (c rgb) scale(f float64) rgb { return rgb{c.r * f, c.g * f, c.b * f} }
func averageRegion(img image.Image, r image.Rectangle) (rgb, float64) {
	r = r.Intersect(img.Bounds())
	if r.Empty() {
		return rgb{}, 0
	}
	var sum, sumSq rgb
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := pixelRGB(img.At(x, y))
			sum = sum.plus(c)
			sumSq = sumSq.plus(rgb{c.r * c.r, c.g * c.g, c.b * c.b})
			n++
		}
	}
	if n == 0 {
		return rgb{}, 0
	}
	mean := sum.scale(1 / float64(n))
	variance := math.Max(0, sumSq.r/float64(n)-mean.r*mean.r) +
		math.Max(0, sumSq.g/float64(n)-mean.g*mean.g) +
		math.Max(0, sumSq.b/float64(n)-mean.b*mean.b)
	return mean, math.Sqrt(variance / 3)
}

func centerSquareCrop(img image.Image) image.Rectangle {
	b := img.Bounds()
	side := b.Dx()
	if b.Dy() < side {
		side = b.Dy()
	}
	x0 := b.Min.X + (b.Dx()-side)/2
	y0 := b.Min.Y + (b.Dy()-side)/2
	return image.Rect(x0, y0, x0+side, y0+side)
}

// detectBoardRect trims a uniform photo background and then refines the square
// grid by maximising checker contrast. It never trusts a partially detected
// edge beyond the decoded image bounds.
func detectBoardRect(img image.Image) image.Rectangle {
	b := img.Bounds()
	base := centerSquareCrop(img)
	if b.Dx() < 8 || b.Dy() < 8 {
		return base
	}
	probe := 6
	corners := []image.Rectangle{
		image.Rect(b.Min.X, b.Min.Y, b.Min.X+probe, b.Min.Y+probe),
		image.Rect(b.Max.X-probe, b.Min.Y, b.Max.X, b.Min.Y+probe),
		image.Rect(b.Min.X, b.Max.Y-probe, b.Min.X+probe, b.Max.Y),
		image.Rect(b.Max.X-probe, b.Max.Y-probe, b.Max.X, b.Max.Y),
	}
	var bg rgb
	var bgStd float64
	vals := make([]rgb, 0, len(corners))
	for _, c := range corners {
		m, s := averageRegion(img, c)
		vals = append(vals, m)
		bgStd += s
	}
	bgStd /= float64(len(corners))
	bg = vals[0]
	for _, v := range vals[1:] {
		bg = bg.plus(v)
	}
	bg = bg.scale(1 / float64(len(vals)))
	uniform := bgStd < 26
	for _, v := range vals {
		if v.dist(bg) > 20 {
			uniform = false
		}
	}
	rect := base
	if uniform {
		const threshold = 22.0
		rowDiff := func(y int) float64 {
			var sum float64
			for x := b.Min.X; x < b.Max.X; x += 2 {
				sum += pixelRGB(img.At(x, y)).dist(bg)
			}
			return sum / float64((b.Dx()+1)/2)
		}
		colDiff := func(x int) float64 {
			var sum float64
			for y := b.Min.Y; y < b.Max.Y; y += 2 {
				sum += pixelRGB(img.At(x, y)).dist(bg)
			}
			return sum / float64((b.Dy()+1)/2)
		}
		x0, x1 := b.Min.X, b.Max.X
		y0, y1 := b.Min.Y, b.Max.Y
		for x0 < x1 && colDiff(x0) < threshold {
			x0++
		}
		for x1 > x0 && colDiff(x1-1) < threshold {
			x1--
		}
		for y0 < y1 && rowDiff(y0) < threshold {
			y0++
		}
		for y1 > y0 && rowDiff(y1-1) < threshold {
			y1--
		}
		if x1-x0 >= 32 && y1-y0 >= 32 && x1-x0 < b.Dx() && y1-y0 < b.Dy() {
			side := x1 - x0
			if y1-y0 < side {
				side = y1 - y0
			}
			rect = image.Rect(x0+(x1-x0-side)/2, y0+(y1-y0-side)/2,
				x0+(x1-x0-side)/2+side, y0+(y1-y0-side)/2+side)
		}
	}
	return refineBoardGrid(img, rect)
}

func boardGridScore(img image.Image, rect image.Rectangle) float64 {
	if rect.Dx() < 16 || rect.Dy() < 16 {
		return -1
	}
	cell := float64(rect.Dx()) / 8
	values := [8][8]float64{}
	for rank := 0; rank < 8; rank++ {
		for file := 0; file < 8; file++ {
			x0 := float64(rect.Min.X) + float64(file)*cell
			y0 := float64(rect.Min.Y) + float64(rank)*cell
			sum, n := 0.0, 0
			// A thin border ring belongs to the square colour, not the piece.
			for _, p := range [][2]float64{
				{0.08, 0.08}, {0.5, 0.06}, {0.92, 0.08},
				{0.06, 0.5}, {0.94, 0.5},
				{0.08, 0.92}, {0.5, 0.94}, {0.92, 0.92},
			} {
				x := int(x0 + p[0]*cell)
				y := int(y0 + p[1]*cell)
				if image.Pt(x, y).In(img.Bounds()) {
					sum += pixelRGB(img.At(x, y)).lum()
					n++
				}
			}
			if n > 0 {
				values[rank][file] = sum / float64(n)
			}
		}
	}
	score := 0.0
	for rank := 0; rank < 8; rank++ {
		for file := 0; file < 8; file++ {
			if file+1 < 8 {
				d := values[rank][file] - values[rank][file+1]
				if d < 0 {
					d = -d
				}
				score += d
			}
			if rank+1 < 8 {
				d := values[rank][file] - values[rank+1][file]
				if d < 0 {
					d = -d
				}
				score += d
			}
		}
	}
	return score
}

func refineBoardGrid(img image.Image, base image.Rectangle) image.Rectangle {
	best := base
	bestScore := boardGridScore(img, base)
	if bestScore < 0 {
		return best
	}
	side := base.Dx()
	step := side / 120
	if step < 1 {
		step = 1
	}
	maxShift := side / 30
	for dy := -maxShift; dy <= maxShift; dy += step {
		for dx := -maxShift; dx <= maxShift; dx += step {
			candidate := image.Rect(base.Min.X+dx, base.Min.Y+dy, base.Max.X+dx, base.Max.Y+dy)
			if !candidate.In(img.Bounds()) || candidate.Dx() < 16 {
				continue
			}
			if score := boardGridScore(img, candidate); score > bestScore {
				best, bestScore = candidate, score
			}
		}
	}
	return best
}

func cropBoardSquare(img image.Image) image.Image {
	rect := detectBoardRect(img)
	type subImager interface {
		SubImage(image.Rectangle) image.Image
	}
	if si, ok := img.(subImager); ok {
		return si.SubImage(rect)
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
	if b.Dy() < side {
		side = b.Dy()
	}
	cell := float64(side) / 8.0
	grid := make([][]string, 8)
	conf := make([][]float64, 8)
	totalConf := 0.0
	occupied := 0
	var boardMean rgb
	lumSamples := make([]float64, 0, 64)
	// First pass calibrates the board's light/dark square levels from the
	// border ring. Pieces rarely occupy the entire ring, and low outliers are
	// trimmed so a large piece does not skew the square calibration.
	for imageRank := 0; imageRank < 8; imageRank++ {
		boardRank := 7 - imageRank
		grid[boardRank] = make([]string, 8)
		conf[boardRank] = make([]float64, 8)
		for file := 0; file < 8; file++ {
			x0 := b.Min.X + int(float64(file)*cell)
			y0 := b.Min.Y + int(float64(imageRank)*cell)
			bg := squareBackground(board, x0, y0, x0+int(cell), y0+int(cell))
			boardMean = boardMean.plus(bg)
			lumSamples = append(lumSamples, bg.lum())
		}
	}
	boardMean = boardMean.scale(1 / 64)
	calibration := robustStd(lumSamples, boardMean.lum())
	for imageRank := 0; imageRank < 8; imageRank++ {
		boardRank := 7 - imageRank
		for file := 0; file < 8; file++ {
			x0 := b.Min.X + int(float64(file)*cell)
			y0 := b.Min.Y + int(float64(imageRank)*cell)
			x1 := b.Min.X + int(float64(file+1)*cell)
			y1 := b.Min.Y + int(float64(imageRank+1)*cell)
			piece, c := classifyCellCalibrated(board, x0, y0, x1, y1, calibration)
			grid[boardRank][file] = piece
			conf[boardRank][file] = c
			totalConf += c
			if piece != "" {
				occupied++
			}
			name := fmt.Sprintf("%c%d", 'a'+file, boardRank+1)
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

func robustStd(values []float64, mean float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j] < sorted[j-1]; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	lo := len(sorted) / 10
	hi := len(sorted) - lo
	if hi <= lo {
		lo, hi = 0, len(sorted)
	}
	var sum, sumSq float64
	for _, v := range sorted[lo:hi] {
		sum += v
		sumSq += v * v
	}
	n := float64(hi - lo)
	m := sum / n
	return math.Sqrt(math.Max(0, sumSq/n-m*m))
}

// squareBackground samples four corner patches inside a cell. The outer 12%
// border is ignored so grid lines and neighbouring squares do not leak in.
func squareBackground(img image.Image, x0, y0, x1, y1 int) rgb {
	w, h := x1-x0, y1-y0
	if w < 4 || h < 4 {
		m, _ := averageRegion(img, image.Rect(x0, y0, x1, y1))
		return m
	}
	pw := maxInt(2, w/8)
	ph := maxInt(2, h/8)
	patches := []image.Rectangle{
		image.Rect(x0+2, y0+2, x0+2+pw, y0+2+ph),
		image.Rect(x1-2-pw, y0+2, x1-2, y0+2+ph),
		image.Rect(x0+2, y1-2-ph, x0+2+pw, y1-2),
		image.Rect(x1-2-pw, y1-2-ph, x1-2, y1-2),
	}
	var mean rgb
	for _, r := range patches {
		m, _ := averageRegion(img, r)
		mean = mean.plus(m)
	}
	return mean.scale(0.25)
}

type cellShape struct {
	areaRatio   float64
	baseRatio   float64
	topRatio    float64
	midRatio    float64
	symmetry    float64
	topCenter   float64
	heightRatio float64
	edgeRatio   float64
	topEdge     float64
}

func measureCell(img image.Image, x0, y0, x1, y1 int, bg rgb, threshold float64) (cellShape, int, int) {
	var sh cellShape
	w, h := x1-x0, y1-y0
	if w <= 0 || h <= 0 {
		return sh, 0, 0
	}
	innerX0 := x0 + int(0.12*float64(w))
	innerX1 := x1 - int(0.12*float64(w))
	innerY0 := y0 + int(0.12*float64(h))
	innerY1 := y1 - int(0.12*float64(h))
	if innerX1 <= innerX0 || innerY1 <= innerY0 {
		return sh, 0, 0
	}
	iw, ih := innerX1-innerX0, innerY1-innerY0
	mask := make([]bool, iw*ih)
	count := 0
	minX, maxX := iw, -1
	minY, maxY := ih, -1
	for y := 0; y < ih; y++ {
		for x := 0; x < iw; x++ {
			c := pixelRGB(img.At(innerX0+x, innerY0+y))
			if c.dist(bg) > threshold {
				mask[y*iw+x] = true
				count++
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if count == 0 || maxX < minX || maxY < minY {
		return sh, 0, 0
	}
	sh.areaRatio = float64(count) / float64(iw*ih)
	sh.heightRatio = float64(maxY-minY+1) / float64(ih)
	rowWidth := func(from, to float64) float64 {
		y0i := minY + int(from*float64(maxY-minY+1))
		y1i := minY + int(to*float64(maxY-minY+1))
		if y1i <= y0i {
			y1i = y0i + 1
		}
		widthMax := 0
		for y := y0i; y < y1i && y <= maxY; y++ {
			first, last := -1, -1
			for x := 0; x < iw; x++ {
				if mask[y*iw+x] {
					if first < 0 {
						first = x
					}
					last = x
				}
			}
			if first >= 0 && last-first+1 > widthMax {
				widthMax = last - first + 1
			}
		}
		return float64(widthMax) / float64(iw)
	}
	sh.baseRatio = rowWidth(0.78, 1.0)
	sh.topRatio = rowWidth(0.0, 0.22)
	sh.midRatio = rowWidth(0.40, 0.60)
	// Continuity of the very top edge separates a flat rook/queen crown from
	// the narrow cross of a king and the point of a bishop.
	topEdgeCount, maxPieceWidth := 0, 0
	for y := minY; y <= maxY; y++ {
		width := 0
		for x := 0; x < iw; x++ {
			if mask[y*iw+x] {
				width++
			}
		}
		if width > maxPieceWidth {
			maxPieceWidth = width
		}
		if y <= minY+(maxY-minY)/12 {
			topEdgeCount = maxInt(topEdgeCount, width)
		}
	}
	if maxPieceWidth > 0 {
		sh.topEdge = float64(topEdgeCount) / float64(maxPieceWidth)
	}
	overlap, union := 0, 0
	for y := 0; y < ih; y++ {
		for x := 0; x < iw; x++ {
			a := mask[y*iw+x]
			b := mask[y*iw+(iw-1-x)]
			if a || b {
				union++
			}
			if a && b {
				overlap++
			}
		}
	}
	if union > 0 {
		sh.symmetry = float64(overlap) / float64(union)
	}
	cx0, cx1 := iw*2/5, iw*3/5
	topN, topCount := 0, 0
	for y := minY; y <= minY+(maxY-minY)/3; y++ {
		for x := cx0; x < cx1; x++ {
			topCount++
			if mask[y*iw+x] {
				topN++
			}
		}
	}
	if topCount > 0 {
		sh.topCenter = float64(topN) / float64(topCount)
	}
	edges := 0
	for y := 0; y < ih; y++ {
		for x := 0; x < iw; x++ {
			if !mask[y*iw+x] {
				continue
			}
			if x == 0 || y == 0 || x == iw-1 || y == ih-1 ||
				!mask[y*iw+x-1] || !mask[y*iw+x+1] || !mask[(y-1)*iw+x] || !mask[(y+1)*iw+x] {
				edges++
			}
		}
	}
	sh.edgeRatio = float64(edges) / float64(count)
	return sh, count, iw * ih
}

func classifyCellCalibrated(img image.Image, x0, y0, x1, y1 int, calibration float64) (string, float64) {
	if x1 <= x0 || y1 <= y0 {
		return "", 0
	}
	bg := squareBackground(img, x0, y0, x1, y1)
	// Adaptive threshold: a low-contrast wooden board needs a smaller cut than
	// a high-contrast diagram, but never so small that JPEG noise becomes a
	// piece.
	threshold := math.Max(18, math.Min(70, 22+0.22*calibration))
	shape, count, total := measureCell(img, x0, y0, x1, y1, bg, threshold)
	if count == 0 || total == 0 {
		return "", 0.86
	}
	// A sparse edge or compression speck is not a piece.
	if shape.areaRatio < 0.035 || shape.heightRatio < 0.22 {
		return "", float64(int(math.Max(0.55, 0.9-shape.areaRatio*4)*100)) / 100
	}
	// Determine piece colour from the dominant signed contrast in the centre.
	var signed, n int
	innerX0 := x0 + (x1-x0)/5
	innerX1 := x1 - (x1-x0)/5
	innerY0 := y0 + (y1-y0)/5
	innerY1 := y1 - (y1-y0)/5
	for y := innerY0; y < innerY1; y++ {
		for x := innerX0; x < innerX1; x++ {
			c := pixelRGB(img.At(x, y))
			if c.dist(bg) <= threshold {
				continue
			}
			signed++
			if c.lum() >= bg.lum() {
				n++
			}
		}
	}
	pieceColor := "w"
	if signed > 0 && n*2 < signed {
		pieceColor = "b"
	}
	kind, kindConf := shapePieceKind(shape)
	piece := kind
	if pieceColor == "b" {
		piece = strings.ToLower(kind)
	}
	conf := 0.45 + 0.35*math.Min(1, shape.areaRatio*2.2) + 0.12*kindConf
	conf -= math.Min(0.18, shape.edgeRatio*0.12)
	if shape.areaRatio < 0.12 || shape.symmetry < 0.35 {
		conf -= 0.1
	}
	if conf < 0.2 {
		conf = 0.2
	}
	if conf > 0.95 {
		conf = 0.95
	}
	return piece, math.Round(conf*100) / 100
}

// shapePieceKind combines silhouette proportions with symmetry. It is a
// heuristic ranking rather than a universal classifier; low margins return a
// reduced confidence and the UI always permits manual correction.
func shapePieceKind(s cellShape) (string, float64) {
	scores := map[string]float64{
		"P": 0, "N": 0, "B": 0, "R": 0, "Q": 0, "K": 0,
	}
	// Pawn: small, narrow, upright and usually symmetric.
	scores["P"] += (1 - clamp01(s.areaRatio/0.38)) * 2.2
	scores["P"] += (1 - clamp01(s.baseRatio/0.72)) * 1.2
	scores["P"] += clamp01(s.symmetry) * 0.5
	// Knight: asymmetric silhouette, medium height, often a protruding head.
	scores["N"] += (1 - clamp01((s.symmetry-0.55)/0.45)) * 2.6
	scores["N"] += (1 - math.Abs(s.areaRatio-0.42)/0.35) * 1.4
	scores["N"] += clamp01(1-s.topCenter) * 0.7
	// Bishop: tall, narrow top, broad base and highly symmetric.
	scores["B"] += clamp01(1-s.topRatio/0.52) * 2.1
	scores["B"] += clamp01((s.heightRatio-0.62)/0.38) * 1.4
	scores["B"] += clamp01(s.baseRatio/0.85) * 0.8
	scores["B"] += clamp01(s.symmetry) * 0.9
	// Rook: broad flat top and base, high symmetry, blocky silhouette.
	scores["R"] += clamp01((s.topRatio-0.42)/0.5) * 1.6
	scores["R"] += clamp01((s.baseRatio-0.45)/0.5) * 1.4
	scores["R"] += clamp01(s.symmetry) * 1.1
	scores["R"] += clamp01(1-math.Abs(s.areaRatio-0.48)/0.4) * 0.5
	scores["R"] += s.topEdge * 1.8
	// Queen: large, high base, complex crown with a broad top.
	scores["Q"] += clamp01((s.areaRatio-0.38)/0.5) * 2.2
	scores["Q"] += clamp01((s.topRatio-0.38)/0.5) * 1.5
	scores["Q"] += clamp01(s.baseRatio/0.9) * 1.0
	scores["Q"] += clamp01(s.symmetry) * 0.7
	scores["Q"] += math.Min(1, s.edgeRatio*1.4) * 0.5
	scores["Q"] += s.topEdge * 1.0
	// King: cross spike in the top centre plus a tall body and wide base.
	scores["K"] += clamp01(s.topCenter/0.8) * 2.3
	scores["K"] += clamp01((s.heightRatio-0.55)/0.45) * 1.2
	scores["K"] += clamp01(s.baseRatio/0.85) * 1.0
	scores["K"] += clamp01(s.symmetry) * 0.8
	// A continuous flat top is a rook/queen crown, not a king's cross.
	scores["K"] -= s.topEdge * 1.2
	scores["K"] += s.topCenter * (1 - s.topEdge) * 2.5
	// Small or short silhouettes cannot be heavy pieces; this prevents a
	// pawn-sized blob from inheriting a king/queen area bonus.
	if s.areaRatio < 0.16 || s.heightRatio < 0.42 {
		for _, k := range []string{"N", "B", "R", "Q", "K"} {
			scores[k] -= 4
		}
	}
	if s.areaRatio > 0.55 || s.heightRatio > 0.88 {
		scores["P"] -= 3
	}
	order := []string{"K", "Q", "R", "B", "N", "P"}
	best, second := "", -1.0
	bestScore := -1.0
	for _, k := range order {
		if scores[k] > bestScore {
			second = bestScore
			best = k
			bestScore = scores[k]
		} else if scores[k] > second {
			second = scores[k]
		}
	}
	margin := clamp01((bestScore - math.Max(0, second)) / 2.5)
	return best, margin
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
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
