package server

import (
	"net/http"

	"go-satranc/internal/lan"
)

// HandleLANPeers returns sanitized, sorted peer display data. It never fetches
// a peer and never expands a peer-provided string into HTML.
func HandleLANPeers(svc *lan.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		if svc == nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": false, "peers": []any{}, "warnings": []string{"LAN keşfi kapalı"}})
			return
		}
		peers := svc.Peers()
		warnings := []string{}
		for _, p := range peers {
			if !p.Verified {
				warnings = append(warnings, "Doğrulanmamış cihaz: "+p.Name)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": svc.Status().Enabled,
			"peers": peers, "warnings": warnings})
	}
}

// HandleLANStatus returns node identity and interface health, never a secret.
func HandleLANStatus(svc *lan.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		if svc == nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": false, "nodeId": "", "interfaces": []string{}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": svc.Status()})
	}
}
