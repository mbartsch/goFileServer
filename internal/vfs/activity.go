package vfs

import (
	"context"
	"log/slog"
	"time"

	"ncclone/internal/users"
)

const activityKeepDays = 90 // shortcut: fixed retention, make it a config value if anyone needs a different one

// ActivityEntry is one line of a user's feed.
type ActivityEntry struct {
	ID                int64
	Actor, Kind, Path string
	IsDir             bool
	At                int64
}

// note records an event for the actor, and for the owner of the storage when someone else acted there.
// A failing feed must never fail the file operation, so errors are only logged. Callers hold the locks of the storages they changed.
func (s *Service) note(ctx context.Context, actor *users.User, kind, viewPath string, n *Node) {
	isDir := n != nil && n.Entry != nil && n.Entry.IsDir
	rows := []struct {
		user int64
		path string
	}{{actor.ID, viewPath}}
	if n != nil && n.OwnerID > 0 && n.OwnerID != actor.ID && n.Entry != nil {
		rows = append(rows, struct {
			user int64
			path string
		}{n.OwnerID, n.Entry.Path}) // in the owner's home the physical path is the view path
	}
	for _, r := range rows {
		if _, err := s.Files.DB.Exec(ctx, `INSERT INTO activity (user_id, actor_name, kind, path, is_dir, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			r.user, actor.Username, kind, r.path, isDir, time.Now().Unix()); err != nil {
			slog.Warn("activity not recorded", "err", err)
		}
	}
}

// Activity returns u's events newest first, starting below id `before` (0 = from the newest); callers fetch limit+1 to detect another page.
func (s *Service) Activity(ctx context.Context, u *users.User, limit int, before int64) ([]ActivityEntry, error) {
	rows, err := s.Files.DB.Query(ctx, `SELECT id, actor_name, kind, path, is_dir, created_at FROM activity WHERE user_id = ? AND (? = 0 OR id < ?) ORDER BY id DESC LIMIT ?`, u.ID, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ActivityEntry
	for rows.Next() {
		var e ActivityEntry
		if err := rows.Scan(&e.ID, &e.Actor, &e.Kind, &e.Path, &e.IsDir, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Notification is an in-app message for one user.
type Notification struct {
	ID            int64
	Message, Link string
	At            int64
	Unread        bool
}

// notify queues a message for a user. Like note, it only logs failures.
func (s *Service) notify(ctx context.Context, userID int64, message, link string) {
	if _, err := s.Files.DB.Exec(ctx, `INSERT INTO notifications (user_id, message, link, created_at) VALUES (?, ?, ?, ?)`, userID, message, link, time.Now().Unix()); err != nil {
		slog.Warn("notification not recorded", "err", err)
	}
}

// Notifications returns u's newest messages; UnreadNotifications counts the ones not yet seen.
func (s *Service) Notifications(ctx context.Context, u *users.User, limit int) ([]Notification, error) {
	rows, err := s.Files.DB.Query(ctx, `SELECT id, message, link, created_at, seen_at = 0 FROM notifications WHERE user_id = ? ORDER BY id DESC LIMIT ?`, u.ID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Notification
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Message, &n.Link, &n.At, &n.Unread); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Service) UnreadNotifications(ctx context.Context, u *users.User) (n int, err error) {
	err = s.Files.DB.QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE user_id = ? AND seen_at = 0`, u.ID).Scan(&n)
	return
}

func (s *Service) MarkNotificationsSeen(ctx context.Context, u *users.User) error {
	_, err := s.Files.DB.Exec(ctx, `UPDATE notifications SET seen_at = ? WHERE user_id = ? AND seen_at = 0`, time.Now().Unix(), u.ID)
	return err
}
