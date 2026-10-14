package jwt

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	defaultTokenTTL = 1 * time.Hour
	maxTokenTTL     = 7 * 24 * time.Hour

	// RefreshTokenTTL is how long a refresh token remains redeemable. It
	// deliberately outlives login token TTLs so a client can stay signed in
	// by refreshing well after its short-lived login token has expired.
	RefreshTokenTTL = 30 * 24 * time.Hour

	// maxAPIKeyTokenLifetime is the server-enforced ceiling on an API-key
	// JWT's exp-iat gap, checked by hand after parsing regardless of what
	// the token itself claims (jwt/v5 has no ParserOption that enforces
	// this) — it's what keeps an API-key JWT short-lived even though the
	// caller, who holds the private key, controls exp/iat.
	maxAPIKeyTokenLifetime = 15 * time.Minute
)

// loginClaims are a human login JWT's claims: the registered ones, plus the
// login session it belongs to (see store.CreateLoginSession), which lets the
// session's revocation end the token before it expires (see
// ParseBearerToken).
type loginClaims struct {
	jwt.RegisteredClaims

	// SessionID is the login session's id, or "" in a token issued before
	// login sessions existed.
	SessionID string `json:"sid,omitempty"`
}

// IssueLoginToken signs and returns a human login JWT for username,
// belonging to login session sessionID. Shared by LoginHandler,
// RefreshHandler, and the OIDC callback (see oidc.go) — every path that hands
// a caller a fresh session ends here.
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
