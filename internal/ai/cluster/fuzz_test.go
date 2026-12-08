package cluster

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func FuzzClusterFrame(f *testing.F) {
	f.Add([]byte(`{"v":1,"type":"hello","workerId":"w"}`))
	f.Add([]byte(`{}`))
	f.Add(bytes.Repeat([]byte("A"), 2000))
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) > 1<<20 {
			return
		}
		var framed bytes.Buffer
		var hdr [4]byte
		binary.BigEndian.PutUint32(hdr[:], uint32(len(body)))
		framed.Write(hdr[:])
		framed.Write(body)
		_, _ = ReadFrame(bytes.NewReader(framed.Bytes()))
	})
}
