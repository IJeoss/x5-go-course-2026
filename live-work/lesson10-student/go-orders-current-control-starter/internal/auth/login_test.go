package auth_test

import (
	"testing"
	"time"

	"example.com/order-service/internal/auth"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestLogin(t *testing.T) {
	manager, err := auth.NewTokenManager(testSecret, 15*time.Minute)
	require.NoError(t, err)

	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	require.NoError(t, err)

	authenticator, err := auth.NewAuthenticator("student", string(hash), manager)
	require.NoError(t, err)

	session, err := authenticator.Login("student", "test-password")
	require.NoError(t, err)
	require.Equal(t, "Bearer", session.TokenType)
	require.EqualValues(t, 900, session.ExpiresIn)

	subject, err := manager.Verify(session.AccessToken)
	require.NoError(t, err)
	require.Equal(t, "student", subject)

	tests := []struct {
		name     string
		login    string
		password string
	}{
		{"wrong login", "unknown", "test-password"},
		{"wrong password", "student", "wrong"},
		{"empty password", "student", ""},
		{"empty login", "", "test-password"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			session, err := authenticator.Login(tt.login, tt.password)
			require.ErrorIs(t, err, auth.ErrInvalidCredentials)
			require.Empty(t, session.AccessToken)
		})
	}
}

func TestAuthenticatorInvalidConfiguration(t *testing.T) {
	manager, err := auth.NewTokenManager(testSecret, time.Minute)
	require.NoError(t, err)

	_, err = auth.NewAuthenticator("", "", manager)
	require.Error(t, err)

	_, err = auth.NewAuthenticator("student", "invalid-hash", manager)
	require.Error(t, err)
}
