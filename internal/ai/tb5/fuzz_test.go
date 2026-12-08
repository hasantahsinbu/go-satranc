package tb5

import "testing"

func FuzzTablebaseHeader(f *testing.F) {
	f.Add([]byte("TB5G\x00\x01\x00\x00"))
	f.Add(make([]byte, 136))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 512 {
			data = data[:512]
		}
		_, _ = decodeHeader(data)
	})
}
