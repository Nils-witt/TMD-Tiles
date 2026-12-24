package auth

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/go-ldap/ldap/v3"
	kitauth "nilswitt.dev/tmd-kit/auth"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth/jwt"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// MethodCertificate is the kit principal's method for a client certificate a
// trusted proxy verified.
const MethodCertificate kitauth.Method = "client_certificate"

// CertificateAccounts finds the account a client certificate belongs to.
type CertificateAccounts interface {
	// FindUserByCommonName returns the username of the account commonName
	// names, or domain.ErrUserNotFound.
	FindUserByCommonName(ctx context.Context, commonName string) (string, error)
}

// ProxyAuth authenticates the clients a reverse proxy that terminates mTLS
// names in Header, read-only.
type ProxyAuth struct {
	// Header carries the client certificate's subject DN (RFC 4514), e.g.
	// X-SSL-Client-DN. Empty turns proxy authentication off.
	Header string
	// TrustedProxies are the peers Header is accepted from.
	TrustedProxies []*net.IPNet
	Accounts       CertificateAccounts
}

// Middleware serves authenticated as the client a trusted proxy names, and
// otherwise every request that isn't authenticated that way.
//
// A bearer token wins over the certificate, since it may grant more. A
// WebSocket handshake is never authenticated here: browsers send a
// certificate along like a cookie, but CORS doesn't cover WebSockets, so any
// site could open one in the user's name.
func (p ProxyAuth) Middleware(authenticated, otherwise http.Handler) http.Handler {
	if p.Header == "" {
		return otherwise
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dn := p.subjectDN(r)
		if dn == "" || hasBearerToken(r) || r.Header.Get("Upgrade") != "" {
			otherwise.ServeHTTP(w, r)
			return
		}

		if !readOnlyAllowed(r) {
			http.Error(w, "a client certificate may only read", http.StatusForbidden)
			return
		}

		username, err := p.username(r.Context(), dn)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to look up the account of a client certificate", "error", err)
			http.Error(w, "failed to check client certificate", http.StatusInternalServerError)

			return
		}

		authenticated.ServeHTTP(w, r.WithContext(contextWithCertificate(r.Context(), username)))
	})
}

// subjectDN returns the DN a trusted proxy names, or "". Only the direct peer
// counts: X-Forwarded-For says nothing about who set the header.
func (p ProxyAuth) subjectDN(r *http.Request) string {
	dn := strings.TrimSpace(r.Header.Get(p.Header))
	if dn == "" {
		return ""
	}

	if !httputil.PeerInSubnets(r, p.TrustedProxies) {
		slog.WarnContext(r.Context(), "ignoring the client certificate header of an untrusted peer",
			"header", p.Header, "peer", r.RemoteAddr)

		return ""
	}

	return dn
}

// username is the account dn's common name belongs to, or a guest: the proxy
// verified the client, so it may see what every user may.
func (p ProxyAuth) username(ctx context.Context, dn string) (string, error) {
	cn := commonName(dn)
	if cn == "" {
		return domain.CertificateGuest(dn), nil
	}

	username, err := p.Accounts.FindUserByCommonName(ctx, cn)
	if errors.Is(err, domain.ErrUserNotFound) {
		return domain.CertificateGuest(dn), nil
	}

	return username, err
}

// commonName returns the first (most specific) CN of dn, as Universam's API
// reads it, or "" without one.
func commonName(dn string) string {
	parsed, err := ldap.ParseDN(dn)
	if err != nil {
		return ""
	}

	for _, rdn := range parsed.RDNs {
		for _, a := range rdn.Attributes {
			if strings.EqualFold(a.Type, "CN") && a.Value != "" {
				return a.Value
			}
		}
	}

	return ""
}

func hasBearerToken(r *http.Request) bool {
	return r.Header.Get("Authorization") != "" || jwt.BearerTokenFromRequest(r) != ""
}

// contextWithCertificate returns a copy of ctx authenticated by a client
// certificate of username: read-only, so a delegated credential.
func contextWithCertificate(ctx context.Context, username string) context.Context {
	return kitauth.WithPrincipal(ContextWithUsername(ctx, username), kitauth.Principal{
		Method: MethodCertificate, Subject: username, ReadOnly: true,
	})
}
