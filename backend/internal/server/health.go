package server

import (
	"context"
	"net/http"
	"time"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

func healthHandler(p Pinger, version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		body := map[string]string{
			"status":  "ok",
			"db":      "ok",
			"version": version,
			"time":    time.Now().UTC().Format(time.RFC3339),
		}

		if err := p.Ping(ctx); err != nil {
			body["status"] = "degraded"
			body["db"] = "down"
			WriteError(w, http.StatusServiceUnavailable, CodeInternal, "service degraded", body)
			return
		}

		WriteJSON(w, http.StatusOK, body, nil)
	}
}
