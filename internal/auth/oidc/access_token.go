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

// accessTokenCachePruneSize is the cache size above which inserting a new
// entry first sweeps out expired ones, keeping the cache from growing
// without bound under a steady stream of distinct tokens.
const accessTokenCachePruneSize = 1024

// AccessTokenAuthenticator authenticates API requests that present a JWT
// access token issued by a trusted OIDC provider directly as their bearer
// token, instead of first exchanging it for a tileserve-go session via the
// browser login flow. The token must be issued by one of the trusted
// issuers, signed with one of that issuer's published keys (its JWKS),
// unexpired, and carry at least one of the accepted audiences. A nil
// *AccessTokenAuthenticator is valid and never handles any token, meaning
// direct access-token authentication is disabled.
type AccessTokenAuthenticator struct {
	// verifiers maps each trusted issuer to its token verifier. The
	// verifiers skip go-oidc's single-audience check; audiences is checked
	// by hand instead (see verify), since any one of them is acceptable.
	verifiers map[string]*oidc.IDTokenVerifier
	audiences []string
	st        *store.Store

	mu    sync.Mutex
	cache map[[sha256.Size]byte]cachedAccessToken
}

type cachedAccessToken struct {
	username string
	expires  time.Time
}

// NewAccessTokenAuthenticator returns an authenticator for access tokens
// issued by login's provider (if login is non-nil) or any of issuers, and
// carrying any of audiences, resolving them to local accounts via st. Each
// of issuers is discovered via its /.well-known/openid-configuration
// document. It returns nil (and nil error) if audiences is empty, meaning
// direct access-token authentication isn't enabled; audiences without any
// issuer to trust, or issuers without any audience, is a configuration
// error.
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

// accessTokenClaims is the subset of access token claims used to resolve a
// local account and reject tokens that aren't access tokens.
type accessTokenClaims struct {
	PreferredUsername string `json:"preferred_username"`
	Email             string `json:"email"`
	// Groups is a pointer so an access token that omits the claim entirely
	// (common: many providers only put groups into the ID token) leaves the
	// account's group membership alone, instead of wiping it the way an
	// empty list would.
	Groups *[]string `json:"groups"`
	// Typ is Keycloak's token type claim ("Bearer" for access tokens, "ID"
	// for ID tokens).
	Typ string `json:"typ"`
}

// AuthenticateAccessToken reports whether raw is a token from one of this
// authenticator's trusted issuers (handled) and, if so, the local username
// it authenticates as. A token from any other issuer — a tileserve-go login
// or API-key JWT, or anything that isn't a JWT at all — is left unhandled
// for the caller's other authentication paths. err is non-nil only for a
// handled token that failed verification or account resolution.
func (a *AccessTokenAuthenticator) AuthenticateAccessToken(ctx context.Context, raw string) (username string, handled bool, err error) {
	if a == nil {
		return "", false, nil
	}

	verifier := a.verifierFor(raw)
	if verifier == nil {
		return "", false, nil
	}

	key := sha256.Sum256([]byte(raw))
	if username, ok := a.cached(key); ok {
		return username, true, nil
	}

	token, claims, err := a.verify(ctx, verifier, raw)
	if err != nil {
		return "", true, err
	}

	profile := oidcClaims{PreferredUsername: claims.PreferredUsername, Email: claims.Email}
	if claims.Groups != nil {
		profile.Groups = *claims.Groups
	}

	username, err = resolveOIDCUsername(ctx, a.st, token, profile, claims.Groups != nil)
	if err != nil {
		return "", true, errors.New("failed to resolve account")
	}

	a.store(key, username, token.Expiry)

	return username, true, nil
}

// verify checks raw's signature, issuer and expiry via verifier, that it
// carries one of the accepted audiences, and that it isn't an ID token,
// returning the verified token and its claims.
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

// verifierFor returns the verifier for raw's (not yet verified) iss claim,
// or nil if raw isn't a JWT or names an issuer that isn't trusted. It only
// decides which verification path a token takes; Verify checks the issuer
// again, against the signature.
func (a *AccessTokenAuthenticator) verifierFor(raw string) *oidc.IDTokenVerifier {
	claims := jwt.RegisteredClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(raw, &claims); err != nil {
		return nil
	}

	return a.verifiers[claims.Issuer]
}

func (a *AccessTokenAuthenticator) cached(key [sha256.Size]byte) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	e, ok := a.cache[key]
	if !ok || time.Now().After(e.expires) {
		return "", false
	}

	return e.username, true
}

func (a *AccessTokenAuthenticator) store(key [sha256.Size]byte, username string, tokenExpiry time.Time) {
	expires := time.Now().Add(accessTokenCacheTTL)
	if tokenExpiry.Before(expires) {
		expires = tokenExpiry
	}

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

	a.cache[key] = cachedAccessToken{username: username, expires: expires}
}
