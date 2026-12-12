package tb5

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

const (
	tb5Magic     = "TB5G\x00\x01\x00\x00"
	headerSize   = 136
	checksumSize = 32
	blockSize    = 64
)

// header is the decoded fixed 136-byte header.
type header struct {
	material    Material
	stateCount  uint64
	slotCount   uint64
	flags       uint32
	wdlOffset   uint64
	wdlBytes    uint64
	dtmOffset   uint64
	dtmBytes    uint64
	indexOffset uint64
	indexCount  uint32
	maxDTM      uint16
	sha         [32]byte
}

func materialFlags(m Material) uint32 {
	f := uint32(1 | 2)
	if materialSpecs[m].pawn {
		f |= 4
	}
	if materialSpecs[m].duplicate {
		f |= 8
	}
	return f
}

func encodeHeader(h header) ([]byte, error) {
	if len(h.material) > 8 {
		return nil, errors.New("material name too long")
	}
	buf := make([]byte, headerSize)
	copy(buf[0:8], tb5Magic)
	binary.LittleEndian.PutUint16(buf[8:10], 1)
	binary.LittleEndian.PutUint16(buf[10:12], headerSize)
	copy(buf[12:20], []byte(h.material))
	binary.LittleEndian.PutUint64(buf[20:28], h.stateCount)
	binary.LittleEndian.PutUint64(buf[28:36], h.slotCount)
	binary.LittleEndian.PutUint32(buf[36:40], h.flags)
	binary.LittleEndian.PutUint64(buf[40:48], h.wdlOffset)
	binary.LittleEndian.PutUint64(buf[48:56], h.wdlBytes)
	binary.LittleEndian.PutUint64(buf[56:64], h.dtmOffset)
	binary.LittleEndian.PutUint64(buf[64:72], h.dtmBytes)
	binary.LittleEndian.PutUint64(buf[72:80], h.indexOffset)
	binary.LittleEndian.PutUint32(buf[80:84], h.indexCount)
	binary.LittleEndian.PutUint16(buf[84:86], h.maxDTM)
	return buf, nil
}

func decodeHeader(buf []byte) (header, error) {
	var h header
	if len(buf) < headerSize {
		return h, errors.New("short header")
	}
	if string(buf[0:8]) != tb5Magic {
		return h, errors.New("bad magic")
	}
	if binary.LittleEndian.Uint16(buf[8:10]) != 1 {
		return h, errors.New("unsupported version")
	}
	if binary.LittleEndian.Uint16(buf[10:12]) != headerSize {
		return h, errors.New("bad header length")
	}
	h.material = Material(bytes.TrimRight(buf[12:20], "\x00"))
	h.stateCount = binary.LittleEndian.Uint64(buf[20:28])
	h.slotCount = binary.LittleEndian.Uint64(buf[28:36])
	h.flags = binary.LittleEndian.Uint32(buf[36:40])
	h.wdlOffset = binary.LittleEndian.Uint64(buf[40:48])
	h.wdlBytes = binary.LittleEndian.Uint64(buf[48:56])
	h.dtmOffset = binary.LittleEndian.Uint64(buf[56:64])
	h.dtmBytes = binary.LittleEndian.Uint64(buf[64:72])
	h.indexOffset = binary.LittleEndian.Uint64(buf[72:80])
	h.indexCount = binary.LittleEndian.Uint32(buf[80:84])
	h.maxDTM = binary.LittleEndian.Uint16(buf[84:86])
	copy(h.sha[:], buf[104:136])
	if !validMaterial(h.material) {
		return h, errors.New("unknown material")
	}
	if h.stateCount != stateCount(h.material) || h.slotCount != h.stateCount*2 {
		return h, errors.New("state count does not match material")
	}
	if h.wdlOffset < headerSize || h.dtmOffset < headerSize || h.indexOffset < headerSize {
		return h, errors.New("payload offset inside header")
	}
	if h.wdlBytes > 1<<31 || h.dtmBytes > 1<<32 || h.indexCount > 1<<20 {
		return h, errors.New("unreasonable payload size")
	}
	if h.wdlOffset+h.wdlBytes > h.dtmOffset {
		return h, errors.New("WDL payload overlaps DTM")
	}
	if h.dtmOffset+h.dtmBytes > h.indexOffset {
		return h, errors.New("DTM payload overlaps index")
	}
	return h, nil
}

// compressBlocks encodes raw bytes with the documented 64-byte block framing:
// u32 runLen, u8 value, u32 literalLen, then literal bytes (little-endian).
func compressBlocks(raw []byte) []byte {
	var out bytes.Buffer
	var hdr [9]byte
	for pos := 0; pos < len(raw); pos += blockSize {
		end := pos + blockSize
		if end > len(raw) {
			end = len(raw)
		}
		block := raw[pos:end]
		same := true
		for _, b := range block[1:] {
			if b != block[0] {
				same = false
				break
			}
		}
		if same {
			binary.LittleEndian.PutUint32(hdr[0:4], uint32(len(block)))
			hdr[4] = block[0]
			binary.LittleEndian.PutUint32(hdr[5:9], 0)
			out.Write(hdr[:])
			continue
		}
		binary.LittleEndian.PutUint32(hdr[0:4], 0)
		hdr[4] = 0
		binary.LittleEndian.PutUint32(hdr[5:9], uint32(len(block)))
		out.Write(hdr[:])
		out.Write(block)
	}
	return out.Bytes()
}

func decompressBlocks(comp []byte, expected int) ([]byte, error) {
	if expected < 0 || expected > 1<<32 {
		return nil, errors.New("invalid expected size")
	}
	out := make([]byte, 0, expected)
	pos := 0
	for pos < len(comp) {
		if pos+9 > len(comp) {
			return nil, errors.New("truncated block header")
		}
		runLen := int(binary.LittleEndian.Uint32(comp[pos : pos+4]))
		value := comp[pos+4]
		litLen := int(binary.LittleEndian.Uint32(comp[pos+5 : pos+9]))
		pos += 9
		if runLen == 0 && litLen == 0 {
			return nil, errors.New("empty block")
		}
		if runLen > 64<<10 || litLen > 64<<10 || runLen+litLen > 64<<10 {
			return nil, errors.New("block exceeds 64 KiB")
		}
		if runLen > 0 {
			if len(out)+runLen > expected {
				return nil, errors.New("run overruns declared output")
			}
			for i := 0; i < runLen; i++ {
				out = append(out, value)
			}
		}
		if litLen > 0 {
			if pos+litLen > len(comp) || len(out)+litLen > expected {
				return nil, errors.New("literal overruns declared output")
			}
			out = append(out, comp[pos:pos+litLen]...)
			pos += litLen
		}
	}
	if len(out) != expected {
		return nil, fmt.Errorf("decoded %d bytes, want %d", len(out), expected)
	}
	return out, nil
}

func packWDL(wdl []int8) []byte {
	out := make([]byte, (len(wdl)+3)/4)
	for i, v := range wdl {
		code := byte(3)
		switch v {
		case threeLoss:
			code = 0
		case threeDraw:
			code = 1
		case threeWin:
			code = 2
		}
		out[i/4] |= code << uint((i%4)*2)
	}
	return out
}

func unpackWDL(raw []byte, slots int) []int8 {
	out := make([]int8, slots)
	for i := 0; i < slots; i++ {
		code := (raw[i/4] >> uint((i%4)*2)) & 3
		switch code {
		case 0:
			out[i] = threeLoss
		case 1:
			out[i] = threeDraw
		case 2:
			out[i] = threeWin
		default:
			out[i] = threeInvalid
		}
	}
	return out
}

func packDTM(dtm []uint16) []byte {
	out := make([]byte, len(dtm)*2)
	for i, v := range dtm {
		binary.LittleEndian.PutUint16(out[i*2:], v)
	}
	return out
}

func unpackDTM(raw []byte, slots int) []uint16 {
	out := make([]uint16, slots)
	for i := 0; i < slots; i++ {
		out[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	return out
}

// writeTableFile serializes one table to a temp path, fsyncs it and renames it
// into place. The caller owns the directory lock.
func writeTableFile(path string, m Material, stateCount, slotCount uint64, wdl []int8, dtm []uint16, maxDTM uint16) (string, uint64, error) {
	wdlRaw := packWDL(wdl)
	dtmRaw := packDTM(dtm)
	wdlComp := compressBlocks(wdlRaw)
	dtmComp := compressBlocks(dtmRaw)
	indexCount := uint32(0)
	indexOffset := uint64(headerSize + len(wdlComp) + len(dtmComp))
	h := header{material: m, stateCount: stateCount, slotCount: slotCount, flags: materialFlags(m),
		wdlOffset: headerSize, wdlBytes: uint64(len(wdlComp)),
		dtmOffset: uint64(headerSize + len(wdlComp)), dtmBytes: uint64(len(dtmComp)),
		indexOffset: indexOffset, indexCount: indexCount, maxDTM: maxDTM}
	hdr, err := encodeHeader(h)
	if err != nil {
		return "", 0, err
	}
	payload := make([]byte, 0, len(wdlComp)+len(dtmComp))
	payload = append(payload, wdlComp...)
	payload = append(payload, dtmComp...)
	sum := sha256.New()
	_, _ = sum.Write(hdr[:104])
	_, _ = sum.Write(payload)
	copy(hdr[104:], sum.Sum(nil))
	data := append(hdr, payload...)
	tmp := path + ".tmp-" + fmt.Sprintf("%d", os.Getpid())
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", 0, err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", 0, err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", 0, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", 0, err
	}
	if d, err := os.Open(filepathDir(path)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	digest := sha256.Sum256(data)
	return fmt.Sprintf("%x", digest[:]), uint64(len(data)), nil
}

func filepathDir(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			if i == 0 {
				return "/"
			}
			return path[:i]
		}
	}
	return "."
}

// readTableFile verifies and decodes one file. It never trusts declared
// lengths until every offset has been checked against the actual file size.
func readTableFile(path string) (Material, []int8, []uint16, header, error) {
	var h header
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil, nil, h, err
	}
	if len(data) < headerSize+checksumSize {
		return "", nil, nil, h, errors.New("short table file")
	}
	h, err = decodeHeader(data[:headerSize])
	if err != nil {
		return "", nil, nil, h, err
	}
	if h.indexOffset > uint64(len(data)) || h.dtmOffset > uint64(len(data)) ||
		h.wdlOffset > uint64(len(data)) {
		return "", nil, nil, h, errors.New("offset beyond file")
	}
	if h.wdlOffset+h.wdlBytes > uint64(len(data)) || h.dtmOffset+h.dtmBytes > uint64(len(data)) {
		return "", nil, nil, h, errors.New("payload beyond file")
	}
	if h.indexOffset+uint64(h.indexCount)*20 > uint64(len(data)) {
		return "", nil, nil, h, errors.New("index beyond file")
	}
	sum := sha256.New()
	_, _ = sum.Write(data[:104])
	_, _ = sum.Write(data[headerSize : h.dtmOffset+h.dtmBytes])
	if !bytes.Equal(sum.Sum(nil), h.sha[:]) {
		return "", nil, nil, h, errors.New("checksum mismatch")
	}
	wdlComp := data[h.wdlOffset : h.wdlOffset+h.wdlBytes]
	dtmComp := data[h.dtmOffset : h.dtmOffset+h.dtmBytes]
	wdlRaw, err := decompressBlocks(wdlComp, int((h.slotCount+3)/4))
	if err != nil {
		return "", nil, nil, h, fmt.Errorf("WDL: %w", err)
	}
	dtmRaw, err := decompressBlocks(dtmComp, int(h.slotCount)*2)
	if err != nil {
		return "", nil, nil, h, fmt.Errorf("DTM: %w", err)
	}
	wdl := unpackWDL(wdlRaw, int(h.slotCount))
	dtm := unpackDTM(dtmRaw, int(h.slotCount))
	return h.material, wdl, dtm, h, nil
}
