package tb5

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const fourDiskMagic = "F4G\x00\x01\x00\x00\x00"

func fourDiskPath(m fourMaterial) string {
	return filepath.Join(fourDiskDir(), "four-"+string(m)+".f4")
}

func fourDiskChecksum(m fourMaterial, wdl, dtm []byte, maxDTM uint16) [32]byte {
	h := sha256.New()
	_, _ = h.Write([]byte(m))
	_, _ = h.Write(wdl)
	_, _ = h.Write(dtm)
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], maxDTM)
	_, _ = h.Write(b[:])
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// writeFourDisk publishes a complete compact prerequisite atomically. It is
// intentionally not listed in manifest.json: only public five-piece .tb5
// tables belong there.
func writeFourDisk(t *fourTable) error {
	n := len(t.dtm8)
	if n == 0 || len(t.wdlPacked) != (n+3)/4 {
		return errors.New("four-piece compact lengths do not match")
	}
	header := make([]byte, 40)
	copy(header[0:8], fourDiskMagic)
	copy(header[8:16], []byte(t.material))
	binary.LittleEndian.PutUint64(header[16:24], uint64(n))
	binary.LittleEndian.PutUint16(header[24:26], t.maxDTM)
	copy(header[32:40], make([]byte, 8))
	sum := fourDiskChecksum(t.material, t.wdlPacked, t.dtm8, t.maxDTM)
	copy(header[32:40], sum[:8])
	payload := make([]byte, 0, len(header)+len(t.wdlPacked)+len(t.dtm8)+32)
	payload = append(payload, header...)
	payload = append(payload, t.wdlPacked...)
	payload = append(payload, t.dtm8...)
	payload = append(payload, sum[:]...)
	path := fourDiskPath(t.material)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if d, err := os.Open(filepath.Dir(path)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func readFourDisk(m fourMaterial) (*fourTable, error) {
	data, err := os.ReadFile(fourDiskPath(m))
	if err != nil {
		return nil, err
	}
	if len(data) < 40+32 {
		return nil, errors.New("short four-piece cache")
	}
	if !bytes.Equal(data[:8], []byte(fourDiskMagic)) {
		return nil, errors.New("bad four-piece cache magic")
	}
	name := fourMaterial(bytes.TrimRight(data[8:16], "\x00"))
	if name != m {
		return nil, errors.New("four-piece cache material mismatch")
	}
	n := binary.LittleEndian.Uint64(data[16:24])
	maxDTM := binary.LittleEndian.Uint16(data[24:26])
	if n != stateCount(KQvKP)*2 {
		return nil, errors.New("four-piece cache slot count mismatch")
	}
	wdlLen := (int(n) + 3) / 4
	if len(data) != 40+wdlLen+int(n)+32 {
		return nil, errors.New("four-piece cache length mismatch")
	}
	wdl := data[40 : 40+wdlLen]
	dtm := data[40+wdlLen : 40+wdlLen+int(n)]
	stored := data[len(data)-32:]
	sum := fourDiskChecksum(m, wdl, dtm, maxDTM)
	if !bytes.Equal(stored[:8], sum[:8]) || !bytes.Equal(stored, sum[:]) {
		return nil, errors.New("four-piece cache checksum mismatch")
	}
	spec, ok := fourSpecs[m]
	if !ok {
		return nil, fmt.Errorf("unknown four-piece material %s", m)
	}
	t := &fourTable{material: m, spec: spec, maxDTM: maxDTM}
	t.wdlPacked = append([]byte(nil), wdl...)
	t.dtm8 = append([]byte(nil), dtm...)
	return t, nil
}

var fourDirState = struct {
	sync.RWMutex
	override string
}{}

func setFourDiskDir(dir string) {
	fourDirState.Lock()
	fourDirState.override = dir
	fourDirState.Unlock()
}

func fourDiskDir() string {
	fourDirState.RLock()
	dir := fourDirState.override
	fourDirState.RUnlock()
	if dir != "" {
		return dir
	}
	return TablebaseDir()
}
