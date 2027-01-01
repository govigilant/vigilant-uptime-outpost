package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"vigilant-uptime-outpost/internal/config"
)

func TestRequireAuth(t *testing.T) {
	tests := []struct {
		name          string
		secret        string
		authorization string
		want          int
	}{
		{"valid secret", "the-secret", "Bearer the-secret", http.StatusOK},
		{"wrong secret", "the-secret", "Bearer wrong", http.StatusUnauthorized},
		{"secret with other scheme", "the-secret", "Basic the-secret", http.StatusUnauthorized},
		{"bare secret", "the-secret", "the-secret", http.StatusUnauthorized},
		{"no header", "the-secret", "", http.StatusUnauthorized},
		{"no secret configured", "", "Bearer ", http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Server{cfg: &config.Config{OutpostSecret: tt.secret}}
			handler := s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodPost, "/run-check", nil)
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}
			rec := httptest.NewRecorder()

			handler(rec, req)

			if rec.Code != tt.want {
				t.Errorf("got status %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
