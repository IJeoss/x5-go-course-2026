package auth_test

import (
	"testing"
	"time"

	"example.com/order-service/internal/auth"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestIssueAndVerify(t *testing.T) {
	manager, err := auth.NewTokenManager(testSecret, time.Minute)
	require.NoError(t, err)

	token, err := manager.Issue("student")
	require.NoError(t, err)

	subject, err := manager.Verify(token)
	require.NoError(t, err)
	require.Equal(t, "student", subject)
}

func TestVerifyInvalidToken(t *testing.T) {
	manager, err := auth.NewTokenManager(testSecret, time.Minute)
	require.NoError(t, err)

	valid := jwt.RegisteredClaims{
		Subject:   "student",
		Issuer:    "order-service",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}

	expired := valid
	expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))

	noExpiration := valid
	noExpiration.ExpiresAt = nil

	wrongIssuer := valid
	wrongIssuer.Issuer = "another-service"

	noSubject := valid
	noSubject.Subject = ""

	tests := []struct {
		name   string
		method jwt.SigningMethod
		claims jwt.RegisteredClaims
		secret string
	}{
		{"expired", jwt.SigningMethodHS256, expired, testSecret},
		{"no expiration", jwt.SigningMethodHS256, noExpiration, testSecret},
		{"wrong issuer", jwt.SigningMethodHS256, wrongIssuer, testSecret},
		{"no subject", jwt.SigningMethodHS256, noSubject, testSecret},
		{"wrong algorithm", jwt.SigningMethodHS384, valid, testSecret},
		{"wrong signature", jwt.SigningMethodHS256, valid, testSecret + "other"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := jwt.NewWithClaims(tt.method, tt.claims)

			signed, err := token.SignedString([]byte(tt.secret))
			require.NoError(t, err)

			_, err = manager.Verify(signed)
			require.ErrorIs(t, err, auth.ErrInvalidToken)
		})
	}

	_, err = manager.Verify("invalid")
	require.ErrorIs(t, err, auth.ErrInvalidToken)
}

func TestInvalidConfiguration(t *testing.T) {
	_, err := auth.NewTokenManager("short", time.Minute)
	require.Error(t, err)

	_, err = auth.NewTokenManager(testSecret, 0)
	require.Error(t, err)
}

func TestIssueEmptySubject(t *testing.T) {
	manager, err := auth.NewTokenManager(testSecret, time.Minute)
	require.NoError(t, err)

	_, err = manager.Issue("")
	require.Error(t, err)
}
