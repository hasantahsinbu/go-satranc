package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

const (
	scannerMaxBytes = 8 << 20
	scannerMaxDim   = 4096
)

var scannerSlots = make(chan struct{}, 2)

var errScannerBusy = errors.New("scanner busy")

// HandleScannerClassify decodes one bounded image and returns an editable FEN.
// Uploads are never written to disk, filenames are ignored and the decoder
// concurrency is bounded so a burst cannot exhaust memory.
func HandleScannerClassify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, ScannerResponse{Error: "method not allowed"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, scannerMaxBytes+4096)
	reader, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusUnsupportedMediaType, ScannerResponse{Error: "multipart/form-data required"})
		return
	}
	var data []byte
	fileParts := 0
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, ScannerResponse{Error: "malformed multipart body"})
			return
		}
		if part.FormName() != "image" {
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 1<<20))
			part.Close()
			continue
		}
		fileParts++
		if fileParts > 1 {
			writeJSON(w, http.StatusBadRequest, ScannerResponse{Error: "exactly one image is allowed"})
			return
		}
		body, err := io.ReadAll(io.LimitReader(part, scannerMaxBytes+1))
		part.Close()
		if err != nil || len(body) > scannerMaxBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, ScannerResponse{Error: "image exceeds 8 MiB"})
			return
		}
		data = body
	}
	if len(data) == 0 {
		writeJSON(w, http.StatusBadRequest, ScannerResponse{Error: "image field is required"})
		return
	}
	select {
	case scannerSlots <- struct{}{}:
	default:
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusServiceUnavailable, ScannerResponse{Error: "scanner busy; retry shortly"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	type result struct {
		resp ScannerResponse
	}
	done := make(chan result, 1)
	go func() {
		// Release only after the bounded decode/classify finishes. A client
		// timeout must not allow another heavy job to exceed the decoder cap.
		defer func() { <-scannerSlots }()
		img, err := decodeScannerImage(data)
		if err != nil {
			done <- result{ScannerResponse{OK: false, Error: err.Error()}}
			return
		}
		done <- result{classifyBoard(img)}
	}()
	select {
	case res := <-done:
		status := http.StatusOK
		if !res.resp.OK {
			status = http.StatusUnprocessableEntity
		}
		writeJSON(w, status, res.resp)
	case <-ctx.Done():
		writeJSON(w, http.StatusRequestTimeout, ScannerResponse{Error: "image processing timed out"})
	}
}
