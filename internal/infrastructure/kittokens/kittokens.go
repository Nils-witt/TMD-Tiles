package kittokens

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"nilswitt.dev/tmd-kit/tokens"
	"nilswitt.dev/tmd-kit/tokens/apitoken"
	"nilswitt.dev/tmd-kit/tokens/mcptoken"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// MaxMapScopes bounds the "map:<uuid>" grants of one token, and so the
// lookups its issue makes.
const MaxMapScopes = 1000

// Store is what the adapters read of the tile server's accounts.
type Store interface {
	FindUserByOIDCSubject(ctx context.Context, subject string) (string, error)
	GetPermissions(ctx context.Context, username string) (domain.Permissions, error)
}

// MapVisibleFunc reports whether username sees the map id: false, not an
// error, for a map that doesn't exist (access.Policy.UserCanViewMap).
type MapVisibleFunc func(ctx context.Context, username string, id uuid.UUID) (bool, error)

// Owners resolves a token's owner, an OIDC subject or "service:<client>",
// to the account it acts as.
type Owners struct {
	st Store
}

// NewOwners resolves owners in st.
func NewOwners(st Store) Owners {
	return Owners{st: st}
}

// Username returns the username of owner's account. An owner without one,
// e.g. a deleted user, gets an error wrapping tokens.ErrUnauthenticated: the
// account is never provisioned from a token, only from a sign-in.
func (o Owners) Username(ctx context.Context, owner string) (string, error) {
	username, err := o.st.FindUserByOIDCSubject(ctx, owner)
	if errors.Is(err, domain.ErrUserNotFound) {
		return "", fmt.Errorf("%w: the token's owner has no account", tokens.ErrUnauthenticated)
	}

	if err != nil {
		return "", fmt.Errorf("resolve token owner: %w", err)
	}

	return username, nil
}

// Authorizer caps an MCP token by its owner's current rights
// (mcptoken.Authorizer). The REST handlers the MCP tools call check the
// owner's rights on every request anyway, maps included, so only what they
// can't tell is dropped here: creating maps.
type Authorizer struct {
	owners     Owners
	st         Store
	mapVisible MapVisibleFunc
}

var (
	_ mcptoken.Authorizer      = Authorizer{}
	_ mcptoken.GrantChecker    = Authorizer{}
	_ mcptoken.GrantSetChecker = Authorizer{}
)

// NewAuthorizer reads rights from st; mapVisible decides which maps a token
// may be granted.
func NewAuthorizer(st Store, mapVisible MapVisibleFunc) Authorizer {
	return Authorizer{owners: NewOwners(st), st: st, mapVisible: mapVisible}
}

// Held drops "maps:create" for an owner who may no longer create maps.
func (a Authorizer) Held(ctx context.Context, owner string, scopes []string) ([]string, error) {
	username, err := a.owners.Username(ctx, owner)
	if err != nil {
		return nil, err
	}

	perms, err := a.st.GetPermissions(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("get permissions: %w", err)
	}

	held := make([]string, 0, len(scopes))

	for _, sc := range scopes {
		if sc == domain.ScopeCreateMaps && !perms.CanCreate && !perms.IsAdmin {
			continue
		}

		held = append(held, sc)
	}

	return held, nil
}

// CheckGrant refuses a "map:<id>" grant whose id is no UUID or names a map
// the owner doesn't see, so a token can't be used to probe for maps.
func (a Authorizer) CheckGrant(ctx context.Context, owner, scope string) error {
	rest, isMap := domain.CutMapScope(scope)
	if !isMap {
		return nil
	}

	id, err := uuid.Parse(rest)
	if err != nil {
		return fmt.Errorf("%w: %q names no map UUID", tokens.ErrInvalid, scope)
	}

	username, err := a.owners.Username(ctx, owner)
	if err != nil {
		return err
	}

	visible, err := a.mapVisible(ctx, username, id)
	if err != nil {
		return fmt.Errorf("check map %s: %w", id, err)
	}

	if !visible {
		return fmt.Errorf("%w: unknown map %s", tokens.ErrInvalid, id)
	}

	return nil
}

// CheckGrants bounds the maps one token lists.
func (a Authorizer) CheckGrants(_ context.Context, _ string, scopes []string) error {
	maps := 0

	for _, sc := range scopes {
		if _, isMap := domain.CutMapScope(sc); isMap {
			maps++
		}
	}

	if maps > MaxMapScopes {
		return fmt.Errorf("%w: a token may list at most %d maps", tokens.ErrInvalid, MaxMapScopes)
	}

	return nil
}

// APITokens authenticates the static API tokens for auth.Middleware.
type APITokens struct {
	svc    *apitoken.Service
	owners Owners
}

// NewAPITokens wraps svc, resolving owners in st.
func NewAPITokens(svc *apitoken.Service, st Store) APITokens {
	return APITokens{svc: svc, owners: NewOwners(st)}
}

// IsAPIToken reports whether raw has the form of the tile server's API
// tokens.
func (t APITokens) IsAPIToken(raw string) bool {
	return tokens.HasKind(raw, Service, tokens.KindAPI)
}

// AuthenticateAPIToken returns the username of raw's owner, and the token.
func (t APITokens) AuthenticateAPIToken(ctx context.Context, raw string) (string, tokens.Token, error) {
	tok, err := t.svc.Authenticate(ctx, raw)
	if err != nil {
		return "", tokens.Token{}, fmt.Errorf("authenticate api token: %w", err)
	}

	username, err := t.owners.Username(ctx, tok.Owner)
	if err != nil {
		return "", tokens.Token{}, err
	}

	return username, tok, nil
}

// MCPTokens authenticates the MCP tokens for auth.MCPTokenMiddleware.
type MCPTokens struct {
	svc    *mcptoken.Service
	owners Owners
}

// NewMCPTokens wraps svc, resolving owners in st.
func NewMCPTokens(svc *mcptoken.Service, st Store) MCPTokens {
	return MCPTokens{svc: svc, owners: NewOwners(st)}
}

// AuthenticateMCPToken returns the username of raw's owner, and the token
// with the scopes its owner holds now.
func (t MCPTokens) AuthenticateMCPToken(ctx context.Context, raw string) (string, mcptoken.Token, error) {
	tok, err := t.svc.Authenticate(ctx, raw)
	if err != nil {
		return "", mcptoken.Token{}, fmt.Errorf("authenticate mcp token: %w", err)
	}

	username, err := t.owners.Username(ctx, tok.Owner)
	if err != nil {
		return "", mcptoken.Token{}, err
	}

	return username, tok, nil
}

// Services are the tile server's token services.
type Services struct {
	API *apitoken.Service
	MCP *mcptoken.Service
}

// NewServices returns the token services storing in pool, whose database
// st reads accounts from.
func NewServices(pool *pgxpool.Pool, st Store, mapVisible MapVisibleFunc, log *slog.Logger) (Services, error) {
	mcp, err := mcptoken.New(pool, mcptoken.Options{
		Service: Service, Scopes: Scopes(), Authorizer: NewAuthorizer(st, mapVisible), Log: log,
	})
	if err != nil {
		return Services{}, fmt.Errorf("mcp tokens: %w", err)
	}

	return Services{API: apitoken.New(pool, Service, log), MCP: mcp}, nil
}
