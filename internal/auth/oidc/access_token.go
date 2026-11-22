package oidc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"

	"nilswitt.dev/tileserve-go/internal/store"
)

// accessTokenCacheTTL bounds how long a verified access token's resolved
// username is reused without re-resolving it against the database (and
// re-syncing group membership). A token's own expiry caps it further.
const accessTokenCacheTTL = time.Minute

// errSignedOut rejects an access token a back-channel logout revoked.
var errSignedOut = errors.New("oidc access token revoked: the user signed out")

// accessTokenCachePruneSize is the cache size above which inserting a new
// entry first sweeps out expired ones, keeping the cache from growing
// without bound under a steady stream of distinct tokens.
const accessTokenCachePruneSize = 1024

// AccessTokenAuthenticator lets API clients present a trusted OIDC provider's
// JWT access token directly as their bearer token. The token must come from a
// trusted issuer, be signed with a key from its JWKS, be unexpired and carry an
// accepted audience. A nil *AccessTokenAuthenticator handles no token.
type AccessTokenAuthenticator struct {
	// The verifiers skip go-oidc's single-audience check; audiences are checked
	// by hand in verify, since any one of them is acceptable.
	verifiers map[string]*oidc.IDTokenVerifier
	audiences []string
	st        *store.Store
	revoked   Revocations

	mu    sync.Mutex
	cache map[[sha256.Size]byte]cachedAccessToken
}

// Revocations tells which access tokens a sign-out at the provider revoked
// (logout.Service).
type Revocations interface {
	Revoked(subject, sid string, issuedAt time.Time) bool
}

type cachedAccessToken struct {
	username string
	expires  time.Time
	// subject, sid and issuedAt are what a logout revokes the token by.
	subject  string
	sid      string
	issuedAt time.Time
}

// SetRevocations makes a refuse the access tokens r revoked, also those it
// verified already.
func (a *AccessTokenAuthenticator) SetRevocations(r Revocations) {
	if a != nil {
		a.revoked = r
	}
}

func (a *AccessTokenAuthenticator) isRevoked(subject, sid string, issuedAt time.Time) bool {
	return a.revoked != nil && a.revoked.Revoked(subject, sid, issuedAt)
}

// NewAccessTokenAuthenticator trusts login's provider (if login is non-nil) and
// issuers, each discovered via its /.well-known/openid-configuration. It
// returns nil if audiences is empty; audiences without issuers, or issuers
// without audiences, is a configuration error.
func NewAccessTokenAuthenticator(ctx context.Context, st *store.Store, login *Authenticator, issuers, audiences []string) (*AccessTokenAuthenticator, error) {
	if len(audiences) == 0 {
		if len(issuers) > 0 {
			return nil, errors.New("oidc-access-token-issuers requires oidc-access-token-audience to be set")
		}

		return nil, nil
	}

	cfg := &oidc.Config{SkipClientIDCheck: true}
	verifiers := make(map[string]*oidc.IDTokenVerifier, len(issuers)+1)

	if login != nil {
		verifiers[login.issuer] = login.provider.Verifier(cfg)
	}

	for _, issuer := range issuers {
		if _, ok := verifiers[issuer]; ok {
			continue
		}

		provider, err := oidc.NewProvider(ctx, issuer)
		if err != nil {
			return nil, fmt.Errorf("discover oidc access token issuer %q: %w", issuer, err)
		}

		verifiers[issuer] = provider.Verifier(cfg)
	}

	if len(verifiers) == 0 {
		return nil, errors.New("oidc-access-token-audience requires an issuer to trust: configure OpenID Connect login (oidc-issuer-url, ...) or set oidc-access-token-issuers")
	}

	return &AccessTokenAuthenticator{
		verifiers: verifiers,
		audiences: audiences,
		st:        st,
		cache:     make(map[[sha256.Size]byte]cachedAccessToken),
	}, nil
}

type accessTokenClaims struct {
	PreferredUsername string `json:"preferred_username"`
	Email             string `json:"email"`
	// Groups is a pointer so a token without the claim (many providers only put
	// it in the ID token) leaves group membership alone instead of wiping it.
	Groups *[]string `json:"groups"`
	// Typ is Keycloak's token type: "Bearer" or "ID".
	Typ string `json:"typ"`
	// SID is the provider session, which a back-channel logout may name.
	SID string `json:"sid"`
}

// AuthenticateAccessToken leaves a token from an untrusted issuer, or one that
// isn't a JWT at all, unhandled for the other authentication paths. err is
// non-nil only for a handled token that failed verification or account
// resolution.
func (a *AccessTokenAuthenticator) AuthenticateAccessToken(ctx context.Context, raw string) (username string, handled bool, err error) {
	if a == nil {
		return "", false, nil
	}

	verifier := a.verifierFor(raw)
	if verifier == nil {
		return "", false, nil
	}

	key := sha256.Sum256([]byte(raw))
	if e, ok := a.cached(key); ok {
		if a.isRevoked(e.subject, e.sid, e.issuedAt) {
			return "", true, errSignedOut
		}

		return e.username, true, nil
	}

	token, claims, err := a.verify(ctx, verifier, raw)
	if err != nil {
		return "", true, err
	}

	if a.isRevoked(token.Subject, claims.SID, token.IssuedAt) {
		return "", true, errSignedOut
	}

	profile := oidcClaims{PreferredUsername: claims.PreferredUsername, Email: claims.Email}
	if claims.Groups != nil {
		profile.Groups = *claims.Groups
	}

	username, err = resolveOIDCUsername(ctx, a.st, token, profile, claims.Groups != nil)
	if err != nil {
		return "", true, errors.New("failed to resolve account")
	}

	a.store(key, cachedAccessToken{
		username: username, subject: token.Subject, sid: claims.SID, issuedAt: token.IssuedAt,
	}, token.Expiry)

	return username, true, nil
}

func (a *AccessTokenAuthenticator) verify(ctx context.Context, verifier *oidc.IDTokenVerifier, raw string) (*oidc.IDToken, accessTokenClaims, error) {
	token, err := verifier.Verify(ctx, raw)
	if err != nil {
		return nil, accessTokenClaims{}, errors.New("invalid oidc access token")
	}

	if !slices.ContainsFunc(token.Audience, func(aud string) bool { return slices.Contains(a.audiences, aud) }) {
		return nil, accessTokenClaims{}, errors.New("oidc access token audience not accepted")
	}

	var claims accessTokenClaims
	if err := token.Claims(&claims); err != nil {
		return nil, accessTokenClaims{}, errors.New("invalid oidc access token claims")
	}

	// An ID token isn't a bearer credential for an API, even if its
	// audience happens to match (e.g. when an accepted audience is the
	// client id); rule out the ones that say what they are.
	if claims.Typ == "ID" || token.Nonce != "" {
		return nil, accessTokenClaims{}, errors.New("id tokens are not accepted as access tokens")
	}

	return token, claims, nil
}

// verifierFor picks the verifier by raw's unverified iss claim. It only chooses
// the verification path; Verify checks the issuer again, against the signature.
func (a *AccessTokenAuthenticator) verifierFor(raw string) *oidc.IDTokenVerifier {
	claims := jwt.RegisteredClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(raw, &claims); err != nil {
		return nil
	}

	return a.verifiers[claims.Issuer]
}

func (a *AccessTokenAuthenticator) cached(key [sha256.Size]byte) (cachedAccessToken, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	e, ok := a.cache[key]
	if !ok || time.Now().After(e.expires) {
		return cachedAccessToken{}, false
	}

	return e, true
}

func (a *AccessTokenAuthenticator) store(key [sha256.Size]byte, entry cachedAccessToken, tokenExpiry time.Time) {
	expires := time.Now().Add(accessTokenCacheTTL)
	if tokenExpiry.Before(expires) {
		expires = tokenExpiry
	}

	entry.expires = expires

	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.cache) >= accessTokenCachePruneSize {
		now := time.Now()
		for k, e := range a.cache {
			if now.After(e.expires) {
				delete(a.cache, k)
			}
		}
	}

	a.cache[key] = entry
}
