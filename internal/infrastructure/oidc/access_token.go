package oidc

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"nilswitt.dev/tmd-kit/oidcauth"

	"nilswitt.dev/tmd-tiles/internal/usecase"
)

// accessTokenCacheTTL bounds how long a verified access token's resolved
// username is reused without re-resolving it against the database (and
// re-syncing group membership). A token's own expiry caps it further.
const accessTokenCacheTTL = time.Minute

// errSignedOut rejects an access token a back-channel logout revoked.
var errSignedOut = errors.New("oidc access token revoked: the user signed out")

// errIDToken rejects an ID token presented as an access token.
var errIDToken = errors.New("id tokens are not accepted as access tokens")

// accessTokenCachePruneSize is the cache size above which inserting a new
// entry first sweeps out expired ones, keeping the cache from growing
// without bound under a steady stream of distinct tokens.
const accessTokenCachePruneSize = 1024

// Verifier verifies the provider's access tokens (oidcauth.Verifier).
type Verifier interface {
	Verify(ctx context.Context, rawToken string) (oidcauth.Principal, error)
}

// AccessTokenAuthenticator lets API clients present a trusted OIDC provider's
// JWT access token directly as their bearer token, and resolves it to the
// local account of its subject. Verifier checks the signature, issuer,
// audience and expiry. A nil *AccessTokenAuthenticator handles no token.
type AccessTokenAuthenticator struct {
	verifier Verifier
	// issuers are those verifier accepts tokens of: a token of another
	// issuer is left to the other authentication paths.
	issuers []string
	// groupsClaim names the claim group membership is synced from.
	groupsClaim string
	st          Accounts
	revoked     Revocations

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
	// principal holds the subject, sid and issue time a logout revokes the
	// token by.
	principal oidcauth.Principal
}

// NewAccessTokenAuthenticator accepts the access tokens verifier verifies,
// from the given issuers. Group membership follows groupsClaim when a token
// carries it.
func NewAccessTokenAuthenticator(verifier Verifier, issuers []string, groupsClaim string, st Accounts) *AccessTokenAuthenticator {
	return &AccessTokenAuthenticator{
		verifier:    verifier,
		issuers:     slices.Clone(issuers),
		groupsClaim: groupsClaim,
		st:          st,
		cache:       make(map[[sha256.Size]byte]cachedAccessToken),
	}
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

// AuthenticateAccessToken leaves a token from an untrusted issuer, or one that
// isn't a JWT at all, unhandled for the other authentication paths. err is
// non-nil only for a handled token that failed verification or account
// resolution.
func (a *AccessTokenAuthenticator) AuthenticateAccessToken(ctx context.Context, raw string) (token usecase.AccessToken, handled bool, err error) {
	if a == nil || !a.handles(raw) {
		return usecase.AccessToken{}, false, nil
	}

	key := sha256.Sum256([]byte(raw))
	if e, ok := a.cached(key); ok {
		if a.isRevoked(e.principal.Subject, e.principal.SID, e.principal.IssuedAt) {
			return usecase.AccessToken{}, true, errSignedOut
		}

		return accessToken(e.username, e.principal), true, nil
	}

	p, err := a.verify(ctx, raw)
	if err != nil {
		return usecase.AccessToken{}, true, err
	}

	if a.isRevoked(p.Subject, p.SID, p.IssuedAt) {
		return usecase.AccessToken{}, true, errSignedOut
	}

	// A token without the groups claim (many providers only put it in the ID
	// token) leaves group membership alone instead of wiping it.
	_, hasGroups := p.Claims[a.groupsClaim]
	profile := oidcClaims{PreferredUsername: p.Username, Email: p.Email, Groups: p.Groups}

	username, err := resolveOIDCUsername(ctx, a.st, p.Issuer, p.Subject, profile, hasGroups)
	if err != nil {
		return usecase.AccessToken{}, true, errors.New("failed to resolve account")
	}

	storeEmail(ctx, a.st, username, p.Email, p.ReadOnly)
	enableUser(ctx, a.st, username, p.IssuedAt, p.ReadOnly)

	a.store(key, cachedAccessToken{username: username, principal: p}, p.ExpiresAt)

	return accessToken(username, p), true, nil
}

func accessToken(username string, p oidcauth.Principal) usecase.AccessToken {
	return usecase.AccessToken{Username: username, ReadOnly: p.ReadOnly, Principal: p}
}

// handles picks the tokens by their unverified iss claim. It only chooses the
// verification path; the verifier checks the issuer again, against the
// signature.
func (a *AccessTokenAuthenticator) handles(raw string) bool {
	claims := jwt.RegisteredClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(raw, &claims); err != nil {
		return false
	}

	return slices.Contains(a.issuers, claims.Issuer)
}

func (a *AccessTokenAuthenticator) verify(ctx context.Context, raw string) (oidcauth.Principal, error) {
	p, err := a.verifier.Verify(ctx, raw)
	if err != nil {
		return oidcauth.Principal{}, errors.New("invalid oidc access token")
	}

	// An ID token isn't a bearer credential for an API, even if its
	// audience happens to match (e.g. when the accepted audience is the
	// client id); rule out the ones that say what they are.
	if typ, _ := p.Claims["typ"].(string); typ == "ID" {
		return oidcauth.Principal{}, errIDToken
	}

	if nonce, _ := p.Claims["nonce"].(string); nonce != "" {
		return oidcauth.Principal{}, errIDToken
	}

	return p, nil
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
