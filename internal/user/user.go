package user

import (
	"context"
	"errors"
	"time"
)

var (
	ErrEmailExists = errors.New("email already exists")
	ErrNotFound    = errors.New("user not found")
)

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type Visibility string

const (
	VisibilityPublic      Visibility = "public"
	VisibilityPrivate     Visibility = "private"
	VisibilityFriendsOnly Visibility = "friends_only"
)

type Profile struct {
	UserID          int64      `json:"user_id"`
	DisplayName     string     `json:"display_name"`
	Bio             string     `json:"bio"`
	CountryCode     string     `json:"country_code,omitempty"`
	AvatarObjectKey string     `json:"-"`
	BannerObjectKey string     `json:"-"`
	BannerPreset    string     `json:"banner_preset"`
	AccentColor     string     `json:"accent_color"`
	Visibility      Visibility `json:"visibility"`
	JoinedAt        time.Time  `json:"joined_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type SettingsUpdate struct {
	DisplayName  string
	Bio          string
	CountryCode  string
	AccentColor  string
	BannerPreset string
	Visibility   Visibility
}

type Store interface {
	Create(ctx context.Context, email, passwordHash string) (User, error)
	ByEmail(ctx context.Context, email string) (User, error)
	ByID(ctx context.Context, id int64) (User, error)
	ProfileByID(ctx context.Context, id int64) (Profile, error)
	UpdateSettings(ctx context.Context, id int64, update SettingsUpdate) (Profile, error)
}
