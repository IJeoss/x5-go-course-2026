package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"example.com/order-service/internal/auth"
)

const maxLoginBodyBytes = 1 << 20

type loginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// loginHandler godoc
// @Summary Получить JWT
// @Tags auth
// @Accept json
// @Produce json
// @Param credentials body loginRequest true "Учетные данные"
// @Success 200 {object} auth.Session
// @Failure 400 {object} errorResponse
// @Failure 401 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/auth/login [post]
func loginHandler(authenticator *auth.Authenticator, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxLoginBodyBytes)

		var input loginRequest
		if !readJSON(w, r, &input) {
			return
		}

		session, err := authenticator.Login(input.Login, input.Password)

		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			writeJSON(w, http.StatusUnauthorized, errorResponse{
				Error: "invalid credentials",
				Code:  "INVALID_CREDENTIALS",
			})
		case err != nil:
			logger.ErrorContext(r.Context(), "login failed", slog.String("error", err.Error()))
			writeJSON(w, http.StatusInternalServerError, errorResponse{
				Error: "internal server error",
				Code:  "INTERNAL_ERROR",
			})
		default:
			writeJSON(w, http.StatusOK, session)
		}
	}
}

func authMiddleware(tokens *auth.TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				writeUnauthorized(w)
				return
			}

			if _, err := tokens.Verify(parts[1]); err != nil {
				writeUnauthorized(w)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeJSON(w, http.StatusUnauthorized, errorResponse{
		Error: "unauthorized",
		Code:  "UNAUTHORIZED",
	})
}
