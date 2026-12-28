package auth

import (
	"context"
	"time"
)

type contextKey string

const (
	// UserContextKey is the context key used to store the authenticated user.
	UserContextKey contextKey = "atlas_auth_user"
)

// User represents an account in multi-user mode.
type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

// Session represents an active login session.
type Session struct {
	Token     string    `json:"token"`
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// UserFromContext retrieves the authenticated user from request context.
func UserFromContext(ctx context.Context) (*User, bool) {
	if ctx == nil {
		return nil, false
	}
	u, ok := ctx.Value(UserContextKey).(*User)
	return u, ok && u != nil
}

// WithUser returns a new context with the authenticated user attached.
func WithUser(ctx context.Context, u *User) context.Context {
	return context.WithValue(ctx, UserContextKey, u)
}

// WatchProgress represents a user's watch progress for a movie or episode.
type WatchProgress struct {
	UserID           int64     `json:"user_id"`
	TMDBID           int       `json:"tmdb_id"`
	MediaType        string    `json:"media_type"` // "movie", "series", "anime"
	Season           int       `json:"season"`
	Episode          int       `json:"episode"`
	ProgressSeconds  int       `json:"progress_seconds"`
	DurationSeconds  int       `json:"duration_seconds"`
	LastWatchedAt    time.Time `json:"last_watched_at"`
}
