package postgres

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsPgErrCode(t *testing.T) {
	t.Parallel()

	uniqueViolation := &pgconn.PgError{Code: "23505"}

	tests := []struct {
		name string
		err  error
		code string
		want bool
	}{
		{name: "matching code", err: uniqueViolation, code: "23505", want: true},
		{name: "wrapped matching code", err: fmt.Errorf("insert: %w", uniqueViolation), code: "23505", want: true},
		{name: "different code", err: uniqueViolation, code: "23503", want: false},
		{name: "non-pg error", err: errors.New("boom"), code: "23505", want: false},
		{name: "nil error", err: nil, code: "23505", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := isPgErrCode(tc.err, tc.code); got != tc.want {
				t.Errorf("isPgErrCode() = %v, want %v", got, tc.want)
			}
		})
	}
}
