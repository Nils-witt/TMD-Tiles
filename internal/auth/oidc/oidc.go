// Package oidc implements OpenID Connect login (authorization code flow),
// provisions local accounts for verified subjects, accepts provider access
// tokens as bearer tokens and handles back-channel logout.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"nilswitt.dev/tileserve-go/internal/auth/jwt"
	"nilswitt.dev/tileserve-go/internal/httputil"

	"nilswitt.dev/tileserve-go/internal/store"
)

// Authenticator runs the authorization code flow against one provider. A nil
// *Authenticator means OIDC login isn't configured.
type Authenticator struct {
	issuer       string
	provider     *oidc.Provider
	verifier     *oidc.IDTokenVerifier
	oauth2Config oauth2.Config
}

// NewAuthenticator discovers the provider at issuerURL via its
// /.well-known/openid-configuration.
func NewAuthenticator(ctx context.Context, issuerURL, clientID, clientSecret, redirectURL string) (*Authenticator, error) {
	provider, err := oidc.NewProvider(ctx, issuerURL)
	if err != nil {
		return nil, fmt.Errorf("discover oidc provider %q: %w", issuerURL, err)
	}

	return &Authenticator{
		issuer:   issuerURL,
		provider: provider,
		verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
		oauth2Config: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint:     provider.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		},
	}, nil
}

const (
	oidcStateCookie    = "tileserve_oidc_state"
	oidcNonceCookie    = "tileserve_oidc_nonce"
	oidcRedirectCookie = "tileserve_oidc_redirect" //nolint:gosec // G101 false positive: a cookie name constant, not a credential
	oidcVerifierCookie = "tileserve_oidc_pkce"     //nolint:gosec // G101 false positive: a cookie name constant, not a credential
	// oidcCookiePath covers both /login/oidc and /login/oidc/callback.
	oidcCookiePath = "/login/oidc"
	oidcFlowTTL    = 5 * time.Minute
)

// LoginHandler serves GET /login/oidc: it stores a fresh state, nonce, PKCE
// verifier and post-login redirect target in short-lived cookies and
// redirects to the provider with the verifier's S256 challenge.
// CallbackHandler checks them on the way back.
func LoginHandler(auth *Authenticator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !httputil.RequireMethod(w, r, http.MethodGet) {
			return
		}

		state, err := randomOIDCValue()
		if err != nil {
			http.Error(w, "failed to start sign-in", http.StatusInternalServerError)
			return
		}

		nonce, err := randomOIDCValue()
		if err != nil {
			http.Error(w, "failed to start sign-in", http.StatusInternalServerError)
			return
		}

		verifier := oauth2.GenerateVerifier()
		redirectTo := sanitizeRedirectPath(r.URL.Query().Get("redirect"))

		setOIDCCookie(w, r, oidcStateCookie, state)
		setOIDCCookie(w, r, oidcNonceCookie, nonce)
		setOIDCCookie(w, r, oidcVerifierCookie, verifier)
		setOIDCCookie(w, r, oidcRedirectCookie, redirectTo)

		authURL := auth.oauth2Config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
		http.Redirect(w, r, authURL, http.StatusFound)
	}
}

// CallbackHandler serves GET /login/oidc/callback: it checks state and nonce,
// exchanges the code for an ID token, resolves or provisions the local account
// and issues a login JWT and refresh token. They are handed over in the
// redirect's URL fragment, never a query parameter, so they stay out of server
// logs and Referer headers.
func CallbackHandler(auth *Authenticator, secret []byte, st *store.Store, lifetimes store.SessionLifetimes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !httputil.RequireMethod(w, r, http.MethodGet) {
			return
		}

		flow := consumeOIDCFlowCookies(w, r)

		ctx := r.Context()

		if errParam := r.URL.Query().Get("error"); errParam != "" {
			// The provider's error text is attacker-controllable, so only the
			// log gets it.
			slog.WarnContext(ctx, "oidc login failed", "reason", "provider_error", "provider_error", errParam)
			http.Error(w, "sign-in failed", http.StatusUnauthorized)

			return
		}

		state := r.URL.Query().Get("state")
		if flow.state == "" || flow.verifier == "" || subtle.ConstantTimeCompare([]byte(state), []byte(flow.state)) != 1 {
			slog.WarnContext(ctx, "oidc login failed", "reason", "invalid_state")
			http.Error(w, "invalid sign-in state", http.StatusBadRequest)

			return
		}

		code := r.URL.Query().Get("code")
		if code == "" {
			slog.WarnContext(ctx, "oidc login failed", "reason", "missing_code")
			http.Error(w, "missing authorization code", http.StatusBadRequest)

			return
		}

		idToken, claims, err := auth.exchangeAndVerify(ctx, code, flow)
		if err != nil {
			slog.WarnContext(ctx, "oidc login failed", "reason", "token_verification", "error", err)
			http.Error(w, "sign-in failed", http.StatusUnauthorized)

			return
		}

		username, err := resolveOIDCUsername(ctx, st, idToken, claims, true)
		if err != nil {
			slog.ErrorContext(ctx, "failed to resolve oidc account", "oidc_subject", idToken.Subject, "error", err)
			http.Error(w, "failed to resolve account", http.StatusInternalServerError)

			return
		}

		token, refreshToken, err := issueOIDCSession(ctx, st, secret, username, claims.SID, lifetimes)
		if err != nil {
			slog.ErrorContext(ctx, "failed to start login session", "user", username, "error", err)
			http.Error(w, "failed to issue token", http.StatusInternalServerError)

			return
		}

		slog.InfoContext(ctx, "oidc login", "user", username, "oidc_issuer", idToken.Issuer)

		fragment := url.Values{}
		fragment.Set("token", token)
		fragment.Set("refresh_token", refreshToken)
		fragment.Set("username", username)

		// consumeOIDCFlowCookies ran redirectTo through sanitizeRedirectPath, so
		// it is a same-origin absolute path.
		http.Redirect(w, r, flow.redirectTo+"#"+fragment.Encode(), http.StatusFound)
	}
}

// oidcFlow is what LoginHandler stored for the callback to check.
type oidcFlow struct {
	redirectTo, state, nonce, verifier string
}

// consumeOIDCFlowCookies leaves "" for a cookie that was missing or expired.
func consumeOIDCFlowCookies(w http.ResponseWriter, r *http.Request) oidcFlow {
	var flow oidcFlow

	flow.state, _ = readAndClearOIDCCookie(w, r, oidcStateCookie)
	flow.nonce, _ = readAndClearOIDCCookie(w, r, oidcNonceCookie)
	flow.verifier, _ = readAndClearOIDCCookie(w, r, oidcVerifierCookie)
	flow.redirectTo, _ = readAndClearOIDCCookie(w, r, oidcRedirectCookie)
	flow.redirectTo = sanitizeRedirectPath(flow.redirectTo)

	return flow
}

// oidcClaims is the subset of ID token profile claims used to resolve or
// provision a local account.
type oidcClaims struct {
	PreferredUsername string `json:"preferred_username"`
	Email             string `json:"email"`
	// Groups is matched against groups.oidc_group_claim on every login.
	// Providers that don't send it simply have no groups.
	Groups []string `json:"groups"`
	// SID lets a back-channel logout by provider session id reach this login
	// session. Without it, only a logout by subject does.
	SID string `json:"sid"`
}

// exchangeAndVerify redeems code with flow's PKCE verifier, so a code
// intercepted on its way back is useless without it, and checks the ID
// token's nonce against flow's, ruling out a token replayed from another
// sign-in attempt. Its errors are for the log, not the client.
func (auth *Authenticator) exchangeAndVerify(ctx context.Context, code string, flow oidcFlow) (*oidc.IDToken, oidcClaims, error) {
	oauth2Token, err := auth.oauth2Config.Exchange(ctx, code, oauth2.VerifierOption(flow.verifier))
	if err != nil {
		return nil, oidcClaims{}, fmt.Errorf("exchange authorization code: %w", err)
	}

	rawIDToken, ok := oauth2Token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, oidcClaims{}, errors.New("provider response did not include an id token")
	}

	idToken, err := auth.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, oidcClaims{}, fmt.Errorf("verify id token: %w", err)
	}

	if flow.nonce == "" || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(flow.nonce)) != 1 {
		return nil, oidcClaims{}, errors.New("invalid sign-in nonce")
	}

	var claims oidcClaims
	if err := idToken.Claims(&claims); err != nil {
		return nil, oidcClaims{}, fmt.Errorf("read id token claims: %w", err)
	}

	return idToken, claims, nil
}

// resolveOIDCUsername matches the subject regardless of issuer (see
// store.FindUserByOIDCSubject) and provisions an account on first login. Groups
// are only synced if syncGroups is set, since access tokens may not carry them.
func resolveOIDCUsername(ctx context.Context, st *store.Store, idToken *oidc.IDToken, claims oidcClaims, syncGroups bool) (string, error) {
	username, err := st.FindUserByOIDCSubject(ctx, idToken.Subject)
	if err == nil {
		if syncGroups {
			syncOIDCGroups(ctx, st, username, claims)
		}

		return username, nil
	}

	if !errors.Is(err, store.ErrUserNotFound) {
		return "", err
	}

	candidate := FirstNonEmpty(claims.PreferredUsername, claims.Email, idToken.Subject)

	u, err := st.CreateOIDCUser(ctx, candidate, idToken.Issuer, idToken.Subject)
	if err != nil {
		return "", err
	}

	if syncGroups {
		syncOIDCGroups(ctx, st, u.Username, claims)
	}

	return u.Username, nil
}

// syncOIDCGroups only logs a failure, so an IdP group that can't be linked
// doesn't lock its members out.
func syncOIDCGroups(ctx context.Context, st *store.Store, username string, claims oidcClaims) {
	if err := st.SyncGroupMembershipByOIDCClaims(ctx, username, claims.Groups); err != nil {
		slog.Error("failed to sync oidc group membership", "user", username, "error", err)
	}
}

func issueOIDCSession(ctx context.Context, st *store.Store, secret []byte, username, sid string, lifetimes store.SessionLifetimes) (token, refreshToken string, err error) {
	session, err := st.CreateLoginSession(ctx, username, sid, lifetimes)
	if err != nil {
		return "", "", err
	}

	token, err = jwt.IssueLoginToken(secret, username, session.ID, session.ExpiresAt)
	if err != nil {
		return "", "", err
	}

	return token, session.RefreshToken, nil
}

// FirstNonEmpty returns the first non-empty value, or "".
func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

// sanitizeRedirectPath allows only same-origin absolute paths, falling back to
// the UI. It stops /login/oidc?redirect=... from becoming an open redirect that
// walks off with the freshly issued token. Control characters are refused
// too: browsers drop tabs and newlines from a URL, so "/\t/evil.example" would
// become the protocol-relative "//evil.example".
func sanitizeRedirectPath(path string) string {
	const fallback = "/ui/"

	isControl := func(r rune) bool { return r < 0x20 || r == 0x7f }

	if path == "" || path[0] != '/' || strings.HasPrefix(path, "//") ||
		strings.ContainsRune(path, '\\') || strings.ContainsFunc(path, isControl) {
		return fallback
	}

	u, err := url.Parse(path)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return fallback
	}

	return path
}

func randomOIDCValue() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate oidc state/nonce: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// requestIsHTTPS also trusts X-Forwarded-Proto from a TLS-terminating proxy. It
// only decides the cookies' Secure attribute.
func requestIsHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setOIDCCookie(w http.ResponseWriter, r *http.Request, name, value string) {
	//nolint:gosec // G124 false positive: Secure is set via requestIsHTTPS(r) below; gosec's checker only recognizes a literal bool
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     oidcCookiePath,
		MaxAge:   int(oidcFlowTTL.Seconds()),
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// readAndClearOIDCCookie expires the cookie whether or not the value is used,
// so a cookie from an abandoned sign-in can't be reused by a later one.
func readAndClearOIDCCookie(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	//nolint:gosec // G124 false positive: Secure is set via requestIsHTTPS(r) below; gosec's checker only recognizes a literal bool
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     oidcCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})

	c, err := r.Cookie(name)
	if err != nil {
		return "", false
	}

	return c.Value, true
}
