package realtime

import (
	"net/http"
	"testing"
)

func TestAblyClientIsPooledAndTuned(t *testing.T) {
	transport, ok := ablyHTTPClient.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("unexpected transport %T", ablyHTTPClient.Transport)
	}
	if transport.MaxIdleConns != 32 || transport.MaxIdleConnsPerHost != 16 {
		t.Fatalf("idle connection limits not tuned: %+v", transport)
	}
	if transport.IdleConnTimeout.String() != "1m30s" {
		t.Fatalf("unexpected idle timeout %v", transport.IdleConnTimeout)
	}
	if NewAbly("app.key:secret").client != ablyHTTPClient {
		t.Fatal("Ably transports do not share the pooled client")
	}
}
