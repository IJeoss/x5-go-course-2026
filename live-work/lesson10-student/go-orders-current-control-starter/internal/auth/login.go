package auth

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Authenticator struct {
	login        string
	passwordHash []byte
	tokens       *TokenManager
}

type Session struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

func NewAuthenticator(login, passwordHash string, tokens *TokenManager) (*Authenticator, error) {
	if strings.TrimSpace(login) == "" {
		return nil, errors.New("empty login")
	}

	if _, err := bcrypt.Cost([]byte(passwordHash)); err != nil {
		return nil, fmt.Errorf("invalid password hash: %w", err)
	}

	return &Authenticator{login, []byte(passwordHash), tokens}, nil
}

func (a *Authenticator) Login(login, password string) (Session, error) {
	if password == "" || len(password) > 72 {
		return Session{}, ErrInvalidCredentials
	}

	passwordOK := bcrypt.CompareHashAndPassword(a.passwordHash, []byte(password)) == nil
	if login != a.login || !passwordOK {
		return Session{}, ErrInvalidCredentials
	}

	token, err := a.tokens.Issue(a.login)
	if err != nil {
		return Session{}, err
	}

	return Session{token, "Bearer", int64(a.tokens.ttl.Seconds())}, nil
}
