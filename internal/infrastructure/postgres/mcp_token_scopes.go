package postgres

import (
	"context"
	"errors"
	"fmt"
)

// ErrMCPTokenNotFound reports an MCP token that is revoked, unknown, or
// already reaches every map.
var ErrMCPTokenNotFound = errors.New("mcp token not found")

// AddMCPTokenScope grants the active MCP token tokenID scope as well, unless it
// holds skipIf. It writes tmd-kit's mcp_token_scopes directly: the kit issues a
// token's scopes once, but a token limited to a list of maps has to reach the
// maps it creates or copies itself. It returns ErrMCPTokenNotFound for a
// revoked or unknown token, or one holding skipIf.
func (s *Store) AddMCPTokenScope(ctx context.Context, tokenID, scope, skipIf string) error {
	tag, err := s.db.Exec(ctx, `
		INSERT INTO mcp_token_scopes (token_id, scope)
		SELECT t.id, $2 FROM mcp_tokens t
		WHERE t.id = $1::uuid AND t.revoked_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM mcp_token_scopes s WHERE s.token_id = t.id AND s.scope = $3)
		ON CONFLICT DO NOTHING
	`, tokenID, scope, skipIf)
	if err != nil {
		return fmt.Errorf("add mcp token scope: %w", err)
	}

	if tag.RowsAffected() == 0 {
		var held bool

		// ON CONFLICT also affects no row: a scope already held is fine.
		if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM mcp_token_scopes WHERE token_id = $1::uuid AND scope = $2)`,
			tokenID, scope).Scan(&held); err != nil {
			return fmt.Errorf("add mcp token scope: %w", err)
		}

		if !held {
			return ErrMCPTokenNotFound
		}
	}

	return nil
}
