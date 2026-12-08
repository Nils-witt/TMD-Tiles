package domain

import "errors"

// ErrMCPTokenNotFound reports an MCP token that is revoked, unknown, or
// already reaches every map.
var ErrMCPTokenNotFound = errors.New("mcp token not found")
