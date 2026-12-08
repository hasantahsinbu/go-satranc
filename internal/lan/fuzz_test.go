package lan

import "testing"

func FuzzLANTSPacket(f *testing.F) {
	f.Add([]byte(`{"magic":"GSLAN1","version":1,"nodeId":"n1","instanceId":"i","name":"x","addr":"192.168.1.2","port":8080,"scheme":"http","sentAt":"2026-01-01T00:00:00Z"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"magic":"GSLAN1","version":1,"nodeId":"n1","addr":"300.0.0.1"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 2048 {
			return
		}
		_, _ = DecodePacket(data, "")
		_, _ = DecodePacket(data, "secret")
	})
}
