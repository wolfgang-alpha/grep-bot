package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"grep-bot/internal/session"
	"grep-bot/pkg/logger"
)

type contextKey string

const sessionContextKey contextKey = "session"

func SessionMiddleware(sessionMgr *session.Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sessionID := chi.URLParam(r, "sessionID")
			if sessionID == "" {
				http.Error(w, "session ID required", http.StatusBadRequest)
				return
			}

			sess, err := sessionMgr.Get(sessionID)
			if err != nil {
				if err == session.ErrSessionNotFound {
					http.Error(w, "session not found", http.StatusNotFound)
					return
				}
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}

			// Update last activity
			sess.UpdateActivity()

			// Add session to context
			ctx := context.WithValue(r.Context(), sessionContextKey, sess)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func GetSessionFromContext(r *http.Request) *session.Session {
	sess, ok := r.Context().Value(sessionContextKey).(*session.Session)
	if !ok {
		return nil
	}
	return sess
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		logger.Info().
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Str("remote_addr", r.RemoteAddr).
			Msg("Request received")

		next.ServeHTTP(w, r)

		logger.Info().
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Dur("duration", time.Since(start)).
			Msg("Request completed")
	})
}
