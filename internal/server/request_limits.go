package server

import "net/http"

const (
	maxRawQueryLength   = 1024
	maxQueryValueLength = 512
)

func queryWithinLimits(r *http.Request) bool {
	if len(r.URL.RawQuery) > maxRawQueryLength {
		return false
	}
	for _, values := range r.URL.Query() {
		for _, value := range values {
			if len(value) > maxQueryValueLength {
				return false
			}
		}
	}
	return true
}
