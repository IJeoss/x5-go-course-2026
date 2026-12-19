package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/require"
)

func TestRequestMiddleware(t *testing.T) {
	tests := []struct {
		name        string
		shouldPanic bool
		wantStatus  int
		messages    []string
	}{
		{"success", false, http.StatusNoContent, []string{"request completed"}},
		{"panic", true, http.StatusInternalServerError, []string{"request panic", "request completed"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			var requestID string

			logger := slog.New(slog.NewJSONHandler(&logs, nil))

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestID = middleware.GetReqID(r.Context())

				if tt.shouldPanic {
					panic("test panic")
				}

				w.WriteHeader(http.StatusNoContent)
			})

			handler := middleware.RequestID(
				requestLoggingMiddleware(logger)(
					recoveryMiddleware(logger)(next),
				),
			)

			request := httptest.NewRequest(http.MethodGet, "/test", nil)
			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, request)

			require.Equal(t, tt.wantStatus, recorder.Code)
			require.NotEmpty(t, requestID)
			require.Equal(t, requestID, recorder.Header().Get("X-Request-ID"))

			decoder := json.NewDecoder(&logs)

			for _, message := range tt.messages {
				var record struct {
					Message   string `json:"msg"`
					RequestID string `json:"request_id"`
					Status    int    `json:"status"`
				}

				require.NoError(t, decoder.Decode(&record))
				require.Equal(t, message, record.Message)
				require.Equal(t, requestID, record.RequestID)

				if message == "request completed" {
					require.Equal(t, tt.wantStatus, record.Status)
				}
			}

			require.ErrorIs(t, decoder.Decode(&struct{}{}), io.EOF)
		})
	}
}

func TestRecoveryAfterResponseStarted(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := w.Write([]byte("partial response"))
		require.NoError(t, err)

		panic("test panic")
	})

	handler := middleware.RequestID(
		requestLoggingMiddleware(logger)(
			recoveryMiddleware(logger)(next),
		),
	)

	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	recorder := httptest.NewRecorder()

	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		handler.ServeHTTP(recorder, request)
	})

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "partial response", recorder.Body.String())
}
