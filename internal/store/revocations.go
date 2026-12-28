package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Access tokens stay valid until they expire, whatever happens to the account
// in Keycloak. Revoking records a moment per user; tokens issued up to then
// are refused by every replica. A user who may still sign in gets a new token
// (the app does this by itself), with their current roles.

// ErrTokenRevoked is returned for a token issued before its user was
// disabled, deleted, demoted or given a new password.
var ErrTokenRevoked = errors.New("token revoked")

// RevokeTokens refuses every token issued to a Keycloak user until now.
func (s *Store) RevokeTokens(ctx context.Context, subs ...string) error {
	return revokeTokens(ctx, s.db, subs)
}

func revokeTokens(ctx context.Context, db execer, subs []string) error {
	if len(subs) == 0 {
		return nil
	}
	_, err := db.Exec(ctx, `
		INSERT INTO token_revocations (keycloak_sub, revoked_at)
		SELECT DISTINCT s, clock_timestamp() FROM unnest($1::text[]) s
		ON CONFLICT (keycloak_sub) DO UPDATE SET revoked_at = greatest(token_revocations.revoked_at, EXCLUDED.revoked_at)`, subs)
	return err
}

// TokenRevoked reports whether a token issued to sub at issuedAt was revoked.
func (s *Store) TokenRevoked(ctx context.Context, sub string, issuedAt time.Time) (bool, error) {
	var revoked bool
	err := s.db.QueryRow(ctx, `SELECT revoked_at >= $2 FROM token_revocations WHERE keycloak_sub = $1`, sub, issuedAt).Scan(&revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return revoked, err
}
