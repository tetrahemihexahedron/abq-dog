package main

import (
	"context"
	"log/slog"
	"net/http"
	"uuid"
)

type requestLoggerKey struct{}

func handlerWithRequestLogger(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var requestID string
		values := r.Header.Values("X-Request-ID")
		// uuid.Parse also accepts other forms; require the usual hyphenated form.
		if len(values) == 1 && len(values[0]) == 36 {
			if _, err := uuid.Parse(values[0]); err == nil {
				requestID = values[0]
			}
		}
		if requestID == "" {
			requestID = uuid.NewV4().String()
		}

		scopedLogger := logger.With(
			"request_id", requestID,
			"method", r.Method,
			"path", r.URL.Path,
		)
		ctx := context.WithValue(r.Context(), requestLoggerKey{}, scopedLogger)
		w.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requestLogger requires a context from a request handled by handlerWithRequestLogger.
func requestLogger(ctx context.Context) *slog.Logger {
	return ctx.Value(requestLoggerKey{}).(*slog.Logger)
}
