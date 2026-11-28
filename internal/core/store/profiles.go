package store

import (
	"context"
	"strings"

	"github.com/rm4n0s/errors"
)

// The Tags of the profiles' list.
const (
	TagProfileInvalid      = "StoreProfileInvalid"
	TagProfileDouble       = "StoreProfileDouble"
	TagClearProfilesFailed = "StoreClearProfilesFailed"
	TagPutProfileFailed    = "StorePutProfileFailed"
	TagProfilesFailed      = "StoreProfilesFailed"
	TagProfileRowInvalid   = "StoreProfileRowInvalid"
	TagProfilesReadFailed  = "StoreProfilesReadFailed"
)

// DefaultProfile is the profile of a new Soft (docs/SPEC.md §22.4, D41).
const DefaultProfile = "rm4n0s"

// profilesTable is the table of Discover's GitHub profiles (docs/SPEC.md §11, §22.4), which
// version 5 added, with the profile of a new Soft.
const profilesTable = `
CREATE TABLE profiles (
  login    TEXT PRIMARY KEY COLLATE NOCASE,
  position INTEGER NOT NULL,
  token    INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;
INSERT INTO profiles (login, position, token) VALUES ('` + DefaultProfile + `', 0, 0);`

// Profile is a GitHub profile of Discover: a row of profiles.
type Profile struct {
	// Login is the user's or organization's login on GitHub.
	Login string
	// Token says that the keyring holds a token of the profile; the token is never here.
	Token bool
}

// Profiles returns the profiles in the user's order; without a database, the profile of a new
// Soft.
func (s *Store) Profiles(ctx context.Context) ([]Profile, error) {
	db, err := s.conn(ctx, false)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []Profile{{Login: DefaultProfile}}, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT login, token FROM profiles ORDER BY position, login")
	if err != nil {
		return nil, errors.NewErr(TagProfilesFailed, err).SetMetadata("path", s.path)
	}
	defer func() { _ = rows.Close() }()
	var out []Profile
	for rows.Next() {
		var p Profile
		var token int64
		if err := rows.Scan(&p.Login, &token); err != nil {
			return nil, errors.NewErr(TagProfileRowInvalid, err).SetMetadata("path", s.path)
		}
		p.Token = token != 0
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.NewErr(TagProfilesReadFailed, err).SetMetadata("path", s.path)
	}
	return out, nil
}

// PutProfiles replaces the profiles with list, in its order, in one transaction. A login is
// there once, in any case.
func (s *Store) PutProfiles(ctx context.Context, list []Profile) error {
	seen := map[string]bool{}
	for _, p := range list {
		if p.Login == "" || len(p.Login) > 100 {
			return errors.New(TagProfileInvalid, "a profile needs a login of at most 100 bytes", "bytes", len(p.Login))
		}
		key := strings.ToLower(p.Login)
		if seen[key] {
			return errors.New(TagProfileDouble, "a profile is in the list once", "login", p.Login)
		}
		seen[key] = true
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM profiles"); err != nil {
		_ = tx.Rollback()
		return errors.NewErr(TagClearProfilesFailed, err).SetMetadata("path", s.path)
	}
	for i, p := range list {
		token := 0
		if p.Token {
			token = 1
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO profiles (login, position, token) VALUES (?, ?, ?)", p.Login, i, token); err != nil {
			_ = tx.Rollback()
			return errors.NewErr(TagPutProfileFailed, err).SetMetadata("path", s.path, "login", p.Login)
		}
	}
	return s.commit(tx)
}
