package jwt

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	defaultTokenTTL = 1 * time.Hour
	maxTokenTTL     = 7 * 24 * time.Hour

	// RefreshTokenTTL outlives login token TTLs so a client can stay signed in
	// by refreshing.
	RefreshTokenTTL = 30 * 24 * time.Hour

	// maxLoginTokenLifetime caps a login JWT's lifetime when verifying it, so
	// a token signed with a leaked secret can't outlive the ones this server
	// issues. The minute over defaultTokenTTL covers clock skew between
	// instances sharing the secret.
	maxLoginTokenLifetime = defaultTokenTTL + time.Minute

	// maxAPIKeyTokenLifetime caps an API-key JWT's lifetime, since the caller
	// holding the private key controls exp and iat. jwt/v5 has no parser option
	// for this, so it's checked by hand.
	maxAPIKeyTokenLifetime = 15 * time.Minute
)

// loginClaims carry the login session id, so revoking the session ends the
// token before it expires.
type loginClaims struct {
	jwt.RegisteredClaims

	// SessionID is "" only in tokens issued before login sessions existed,
	// which are no longer accepted.
	SessionID string `json:"sid,omitempty"`
}

// IssueLoginToken signs a login JWT for username in login session sessionID.
func IssueLoginToken(secret []byte, username string, sessionID uuid.UUID) (string, error) {
	now := time.Now()
	claims := loginClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   username,
			ExpiresAt: jwt.NewNumericDate(now.Add(defaultTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
		SessionID: sessionID.String(),
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}
