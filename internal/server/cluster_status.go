package server

import (
	"net/http"

	"go-satranc/internal/ai/cluster"
)

// HandleClusterStatus returns a redacted cluster health projection. It never
// exposes tokens, worker addresses or pprof data.
func HandleClusterStatus(master *cluster.Master) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		if master == nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": false, "workers": 0})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": master.Status()})
	}
}
