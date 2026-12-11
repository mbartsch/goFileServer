// Package users manages accounts, account passwords and app passwords (the desktop client's credentials).
package users

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"ncclone/internal/db"
	"ncclone/internal/files"
)

var (
	ErrNotFound     = errors.New("user not found")
	ErrBadUsername  = errors.New("username must be 1-64 chars of a-z A-Z 0-9 . _ @ - and not start with '.'")
	ErrExists       = errors.New("user or group already exists")
	ErrInvalid      = errors.New("invalid account or group settings")
	ErrLastAdmin    = errors.New("cannot disable or demote the last enabled local administrator")
	ErrWeakPassword = errors.New("password must contain 10-72 bytes")
)

type User struct {
	ID            int64
	Username      string
	DisplayName   string
	Email         string
	IsAdmin       bool
	LocalAdmin    bool
	Disabled      bool
	HomeStorageID int64
	Quota         int64
	passwordHash  string
}

type Service struct {
	DB    *db.DB
	Files *files.Service
}

// Usernames end up in URLs and in the home folder path, so keep them to a safe charset.
var validName = regexp.MustCompile(`^[a-zA-Z0-9_@-][a-zA-Z0-9._@-]{0,63}$`)

const cols = `id, username, display_name, email, is_admin, disabled, home_storage_id, password_hash, quota,
	(is_admin OR EXISTS (SELECT 1 FROM identities WHERE identities.user_id = users.id AND provider_admin = TRUE))`

func scan(r interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	err := r.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.LocalAdmin, &u.Disabled, &u.HomeStorageID, &u.passwordHash, &u.Quota, &u.IsAdmin)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *Service) ByName(ctx context.Context, username string) (*User, error) {
	return scan(s.DB.QueryRow(ctx, `SELECT `+cols+` FROM users WHERE lower(username) = lower(?)`, username))
}

func (s *Service) ByID(ctx context.Context, id int64) (*User, error) {
	return scan(s.DB.QueryRow(ctx, `SELECT `+cols+` FROM users WHERE id = ?`, id))
}

func (s *Service) Count(ctx context.Context) (n int, err error) {
	err = s.DB.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return
}

// Create adds a user and their home storage. password may be empty (SSO-only users).
func (s *Service) Create(ctx context.Context, username, displayName, email, password string, admin bool) (*User, error) {
	if !validName.MatchString(username) {
		return nil, ErrBadUsername
	}
	hash := ""
	if password != "" {
		if len(password) < 10 || len(password) > 72 {
			return nil, ErrWeakPassword
		}
		h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		hash = string(h)
	}
	if displayName == "" {
		displayName = username
	}
	var id int64
	err := s.DB.InTx(ctx, func(tx *db.Tx) error {
		if err := tx.Lock(ctx, accountLock); err != nil {
			return err
		}
		var exists int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE lower(username) = lower(?)`, username).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			return ErrExists
		}
		sid, err := s.Files.CreateHome(ctx, tx, username)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO users (username, display_name, email, password_hash, is_admin, home_storage_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`, username, displayName, email, hash, admin, sid, time.Now().Unix()).Scan(&id)
	})
	if err != nil {
		return nil, err
	}
	return s.ByID(ctx, id)
}

func (s *Service) SetPassword(ctx context.Context, id int64, password string) error {
	if len(password) < 10 || len(password) > 72 {
		return ErrWeakPassword
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	r, err := s.DB.Exec(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, string(h), id)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// SetProfile lets a user change their own display name and email.
func (s *Service) SetProfile(ctx context.Context, id int64, displayName, email string) error {
	displayName, email = strings.TrimSpace(displayName), strings.TrimSpace(email)
	if len(displayName) > 100 || len(email) > 254 || strings.ContainsAny(displayName+email, "\r\n\x00") || (email != "" && !strings.Contains(email, "@")) {
		return ErrInvalid
	}
	_, err := s.DB.Exec(ctx, `UPDATE users SET display_name = ?, email = ? WHERE id = ?`, displayName, email, id)
	return err
}

// dummyHash keeps timing similar whether or not the user exists.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("x"), bcrypt.DefaultCost)

// CheckPassword verifies an account password. Disabled and password-less users never match.
func (s *Service) CheckPassword(ctx context.Context, username, password string) (*User, bool) {
	u, err := s.ByName(ctx, username)
	if err != nil || u.passwordHash == "" {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return nil, false
	}
	if bcrypt.CompareHashAndPassword([]byte(u.passwordHash), []byte(password)) != nil || u.Disabled {
		return nil, false
	}
	return u, true
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// NewAppPassword creates a random app password; the plain value is only returned here.
// App passwords are 72 random characters, so a fast hash (not bcrypt) is enough.
func (s *Service) NewAppPassword(ctx context.Context, userID int64, name string) (string, error) {
	b := make([]byte, 36)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	_, err := s.DB.Exec(ctx, `INSERT INTO app_passwords (user_id, name, token_hash, created_at) VALUES (?, ?, ?, ?)`,
		userID, name, hashToken(tok), time.Now().Unix())
	return tok, err
}

// CheckAppPassword returns the user owning token if the login name matches (case-insensitive like Nextcloud).
func (s *Service) CheckAppPassword(ctx context.Context, username, token string) (*User, bool) {
	var uid, apID, lastUsed int64
	err := s.DB.QueryRow(ctx, `SELECT user_id, id, last_used FROM app_passwords WHERE token_hash = ?`, hashToken(token)).Scan(&uid, &apID, &lastUsed)
	if err != nil {
		return nil, false
	}
	u, err := s.ByID(ctx, uid)
	if err != nil || u.Disabled || !strings.EqualFold(u.Username, username) {
		return nil, false
	}
	// Every client request lands here; writing each time would queue them all behind SQLite's single writer.
	if now := time.Now().Unix(); now-lastUsed >= 3600 {
		s.DB.Exec(ctx, `UPDATE app_passwords SET last_used = ? WHERE id = ?`, now, apID)
	}
	return u, true
}

// RevokeAccess signs u out everywhere: every browser session and every app password. Used when an admin sets a new
// password, which usually means the account was taken over.
func (s *Service) RevokeAccess(ctx context.Context, id int64) error {
	return s.DB.InTx(ctx, func(tx *db.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM app_passwords WHERE user_id = ?`, id)
		return err
	})
}

func (s *Service) DeleteAppPassword(ctx context.Context, token string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM app_passwords WHERE token_hash = ?`, hashToken(token))
	return err
}
