package handler

import (
	"errors"
	"net/mail"
	"regexp"
	"time"
	"unicode/utf8"

	"app/internal/user"
)

var accentColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func validateEmail(value string) error {
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || len(value) > 254 {
		return errors.New("enter a valid email address")
	}
	return nil
}

func validatePassword(value string) error {
	if len(value) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if len([]byte(value)) > 72 {
		return errors.New("password must be at most 72 bytes")
	}
	return nil
}

func validateUsername(value string) error {
	length := utf8.RuneCountInString(value)
	if length < 2 || length > 40 {
		return errors.New("username must be between 2 and 40 characters")
	}
	return nil
}

func validateInitialTimeBank(value user.TimeBankInitial) error {
	const maximumSeconds = int64(10 * 365 * 24 * 60 * 60)
	if value.BalanceSeconds < -maximumSeconds || value.BalanceSeconds > maximumSeconds {
		return errors.New("local HabitReserve balance is outside the supported range")
	}
	if value.ActivityElapsedSeconds < 0 || value.ActivityElapsedSeconds > maximumSeconds {
		return errors.New("local activity time is outside the supported range")
	}
	if value.Mode != "idle" && value.Mode != "working" && value.Mode != "playing" {
		return errors.New("local HabitReserve mode is invalid")
	}
	if value.ActivityMode != "" && value.ActivityMode != "working" && value.ActivityMode != "playing" {
		return errors.New("local activity mode is invalid")
	}
	if value.Mode != "idle" && value.ActivityMode != value.Mode {
		return errors.New("local activity mode must match a running timer")
	}
	if len(value.Sessions) > 2000 {
		return errors.New("local HabitReserve has too many sessions to import")
	}
	for _, session := range value.Sessions {
		if session.Mode != "working" && session.Mode != "playing" {
			return errors.New("local HabitReserve session mode is invalid")
		}
		actualDuration := int64(session.EndedAt.Sub(session.StartedAt) / time.Second)
		if session.DurationSeconds <= 0 || session.DurationSeconds > maximumSeconds || session.StartedAt.IsZero() ||
			session.StartedAt.Before(time.Now().Add(-10*365*24*time.Hour)) || session.EndedAt.After(time.Now().Add(time.Minute)) ||
			actualDuration != session.DurationSeconds {
			return errors.New("local HabitReserve session is invalid")
		}
	}
	return nil
}

func validateSettings(displayName, bio, countryCode, accentColor, bannerPreset string, visibility user.Visibility) error {
	if err := validateUsername(displayName); err != nil {
		return errors.New("display name must be between 2 and 40 characters")
	}
	if utf8.RuneCountInString(bio) > 280 {
		return errors.New("bio must be at most 280 characters")
	}
	if countryCode != "" && (len(countryCode) != 2 || countryCode[0] < 'A' || countryCode[0] > 'Z' || countryCode[1] < 'A' || countryCode[1] > 'Z') {
		return errors.New("country code must contain two letters")
	}
	if !accentColorPattern.MatchString(accentColor) {
		return errors.New("accent color must be a six-digit hex color")
	}
	if bannerPreset != "midnight" && bannerPreset != "sunset" && bannerPreset != "dusk" && bannerPreset != "breeze" {
		return errors.New("banner preset must be midnight, sunset, dusk, or breeze")
	}
	if visibility != user.VisibilityPublic && visibility != user.VisibilityPrivate && visibility != user.VisibilityFriendsOnly {
		return errors.New("visibility must be public, private, or friends_only")
	}
	return nil
}
