package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func scannerFixture() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 640, 640))
	light := color.RGBA{220, 214, 200, 255}
	dark := color.RGBA{120, 110, 95, 255}
	for r := 0; r < 8; r++ {
		for f := 0; f < 8; f++ {
			c := light
			if (r+f)&1 == 1 {
				c = dark
			}
			for y := r * 80; y < (r+1)*80; y++ {
				for x := f * 80; x < (f+1)*80; x++ {
					img.Set(x, y, c)
				}
			}
		}
	}
	drawPiece := func(file, rank int, glyph color.RGBA) {
		cx, cy := file*80+40, (7-rank)*80+40
		for y := -22; y <= 22; y++ {
			for x := -22; x <= 22; x++ {
				if x*x+y*y <= 22*22 {
					img.Set(cx+x, cy+y, glyph)
				}
			}
		}
	}
	drawPiece(4, 0, color.RGBA{245, 245, 245, 255}) // white king e1
	drawPiece(4, 7, color.RGBA{20, 20, 20, 255})    // black king e8
	drawPiece(0, 0, color.RGBA{245, 245, 245, 255}) // white rook a1
	drawPiece(7, 7, color.RGBA{20, 20, 20, 255})    // black rook h8
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func multipartImage(t *testing.T, field, filename string, data []byte) (*http.Request, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/scanner/classify", &body)
	return req, mw.FormDataContentType()
}

func TestScannerClassifyFixture(t *testing.T) {
	req, ct := multipartImage(t, "image", "board.png", scannerFixture())
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	HandleScannerClassify(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp ScannerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.Width != 8 || resp.Height != 8 || len(resp.Squares) != 64 {
		t.Fatalf("unexpected response %+v", resp)
	}
	if strings.Count(resp.FEN, "/") != 7 {
		t.Fatalf("FEN rows: %q", resp.FEN)
	}
	occupied := 0
	for _, sq := range resp.Squares {
		if sq.Piece != "" {
			occupied++
		}
	}
	if occupied < 2 {
		t.Fatalf("expected occupied squares, got %d (%q)", occupied, resp.FEN)
	}
	bySquare := map[string]ScannerSquare{}
	for _, sq := range resp.Squares {
		bySquare[sq.Square] = sq
	}
	// The image top row is rank 8; e1/e8/a1/h8 must not be vertically flipped.
	for _, name := range []string{"e1", "e8", "a1", "h8"} {
		if bySquare[name].Piece == "" {
			t.Errorf("expected a piece on %s, got empty (FEN %q)", name, resp.FEN)
		}
	}
	if resp.Confidence <= 0 || resp.Confidence > 1 {
		t.Fatalf("confidence out of range: %v", resp.Confidence)
	}
}

func TestScannerRejectsBadInputs(t *testing.T) {
	// Non-multipart.
	rec := httptest.NewRecorder()
	HandleScannerClassify(rec, httptest.NewRequest(http.MethodPost, "/api/scanner/classify", strings.NewReader("x")))
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("non-multipart status %d", rec.Code)
	}
	// No image field.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("other", "x")
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/scanner/classify", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec = httptest.NewRecorder()
	HandleScannerClassify(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing image status %d", rec.Code)
	}
	// Corrupt image.
	req, ct := multipartImage(t, "image", "x.png", []byte("not an image"))
	req.Header.Set("Content-Type", ct)
	rec = httptest.NewRecorder()
	HandleScannerClassify(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("corrupt image status %d: %s", rec.Code, rec.Body.String())
	}
	// Two image fields.
	var two bytes.Buffer
	tw := multipart.NewWriter(&two)
	for _, name := range []string{"a.png", "b.png"} {
		fw, _ := tw.CreateFormFile("image", name)
		_, _ = fw.Write(scannerFixture())
	}
	_ = tw.Close()
	req = httptest.NewRequest(http.MethodPost, "/api/scanner/classify", &two)
	req.Header.Set("Content-Type", tw.FormDataContentType())
	rec = httptest.NewRecorder()
	HandleScannerClassify(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("two images status %d", rec.Code)
	}
}

func TestScannerDimensionLimitBeforeDecode(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 5000, 10))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	if _, err := decodeScannerImage(buf.Bytes()); err == nil {
		t.Fatal("oversized dimension accepted")
	}
}
