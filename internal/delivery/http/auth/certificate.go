package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	kitauth "nilswitt.dev/tmd-kit/auth"
	"nilswitt.dev/tmd-kit/proxyauth"
	"nilswitt.dev/tmd-kit/tokens"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth/jwt"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// CertificateAccounts finds the account a client certificate belongs to.
type CertificateAccounts interface {
	// FindUserByCommonName returns the username of the account commonName
	// names, or domain.ErrUserNotFound.
	FindUserByCommonName(ctx context.Context, commonName string) (string, error)
	// FindUserByEmail does the same for the account with that email address.
	FindUserByEmail(ctx context.Context, email string) (string, error)
}

// ProxyAuth authenticates the clients whose certificate a reverse proxy that
// terminates mTLS verified, as the account the certificate names.
type ProxyAuth struct {
	// Certificates tells which requests are such a client's.
	Certificates proxyauth.Authenticator
	// MatchEmail compares the common name with the accounts' email addresses
	// instead of their usernames.
	MatchEmail bool
	Accounts   CertificateAccounts
	// WebSocket also accepts WebSocket handshakes. Only for a route whose
	// handler refuses the handshakes of other sites when
	// AuthenticatedByCertificate (see proxyauth.Authenticator.CommonNameForWebSocket).
	WebSocket bool
}

// Middleware serves authenticated as the client a trusted proxy names, and
// otherwise every request that isn't authenticated that way.
//
// A bearer token wins over the certificate, also one in ?token=, which tmd-kit
// doesn't know of. A WebSocket handshake is refused unless WebSocket is set
// (see proxyauth.Authenticator.CommonName).
func (p ProxyAuth) Middleware(authenticated, otherwise http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cn, ok := p.commonName(r)
		if !ok || jwt.BearerTokenFromRequest(r) != "" {
			otherwise.ServeHTTP(w, r)
			return
		}

		username, err := p.username(r.Context(), cn)
		if errors.Is(err, domain.ErrUserNotFound) {
			slog.WarnContext(r.Context(), "rejected a client certificate that names no account")
			http.Error(w, "unknown client certificate user", http.StatusUnauthorized)

			return
		}

		if err != nil {
			slog.ErrorContext(r.Context(), "failed to look up the account of a client certificate", "error", err)
			http.Error(w, "failed to check client certificate", http.StatusInternalServerError)

			return
		}

		authenticated.ServeHTTP(w, r.WithContext(contextWithCertificate(r.Context(), username)))
	})
}

// commonName is the common name of the certificate that authenticates r.
func (p ProxyAuth) commonName(r *http.Request) (string, bool) {
	if p.WebSocket {
		return p.Certificates.CommonNameForWebSocket(r)
	}

	return p.Certificates.CommonName(r)
}

// username is the account the common name cn belongs to, or
// domain.ErrUserNotFound.
func (p ProxyAuth) username(ctx context.Context, cn string) (string, error) {
	if p.MatchEmail {
		return p.Accounts.FindUserByEmail(ctx, cn)
	}

	return p.Accounts.FindUserByCommonName(ctx, cn)
}

// AuthenticatedByCertificate tells whether a client certificate, which a
// browser sends by itself, authenticated the request of ctx.
func AuthenticatedByCertificate(ctx context.Context) bool {
	p, ok := kitauth.FromContext(ctx)

	return ok && p.Method == kitauth.MethodCertificate
}

// contextWithCertificate returns a copy of ctx authenticated by a client
// certificate of username, with all their rights. Only tmd-kit's token routes
// refuse it, as they want a sign-in with the provider.
func contextWithCertificate(ctx context.Context, username string) context.Context {
	return kitauth.WithPrincipal(ContextWithUsername(ctx, username), kitauth.Principal{
		Method: kitauth.MethodCertificate, Subject: username, OwnerKind: tokens.OwnerUser,
	})
}
