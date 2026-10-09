package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	appauth "app/internal/auth"
	"app/internal/user"
)

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	found, err := h.accounts.ByID(r.Context(), id)
	if errors.Is(err, user.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "user no longer exists")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load user")
		return
	}
	profile, err := h.accounts.ProfileByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load profile")
		return
	}
	result := map[string]any{"user": found, "profile": profile}
	if r.URL.Query().Get("include") == "stats" {
		stats, err := h.timeBanks.TimeBankStats(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load profile activity")
			return
		}
		result["stats"] = stats
		ranking, err := h.rankings.Ranking(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load ranking")
			return
		}
		result["ranking"] = ranking
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *AuthHandler) Settings(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if r.Method == http.MethodGet {
		profile, err := h.accounts.ProfileByID(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load settings")
			return
		}
		found, err := h.accounts.ByID(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load account")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"profile": profile, "user": found})
		return
	}
	if r.Method != http.MethodPatch {
		w.Header().Set("Allow", "GET, PATCH")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		DisplayName         string          `json:"display_name"`
		Bio                 string          `json:"bio"`
		CountryCode         string          `json:"country_code"`
		AccentColor         string          `json:"accent_color"`
		BannerPreset        string          `json:"banner_preset"`
		Visibility          user.Visibility `json:"visibility"`
		AllowFriendRequests bool            `json:"allow_friend_requests"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	input.Bio = strings.TrimSpace(input.Bio)
	input.CountryCode = strings.ToUpper(strings.TrimSpace(input.CountryCode))
	input.AccentColor = strings.ToLower(strings.TrimSpace(input.AccentColor))
	input.BannerPreset = strings.ToLower(strings.TrimSpace(input.BannerPreset))
	if err := validateSettings(input.DisplayName, input.Bio, input.CountryCode, input.AccentColor, input.BannerPreset, input.Visibility); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	profile, err := h.accounts.UpdateSettings(r.Context(), id, user.SettingsUpdate{
		DisplayName:         input.DisplayName,
		Bio:                 input.Bio,
		CountryCode:         input.CountryCode,
		AccentColor:         input.AccentColor,
		BannerPreset:        input.BannerPreset,
		Visibility:          input.Visibility,
		AllowFriendRequests: input.AllowFriendRequests,
	})
	if errors.Is(err, user.ErrDisplayNameExists) {
		writeError(w, http.StatusConflict, "username is already in use")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save settings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": profile})
}

func (h *AuthHandler) Account(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if r.Method == http.MethodDelete {
		h.deleteAccount(w, r, id)
		return
	}
	if r.Method != http.MethodPatch {
		w.Header().Set("Allow", "PATCH, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Email           string `json:"email"`
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	found, err := h.accounts.ByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user no longer exists")
		return
	}
	if !appauth.CheckPassword(found.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if err := validateEmail(email); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	passwordHash := ""
	if input.NewPassword != "" {
		if err := validatePassword(input.NewPassword); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		passwordHash, err = appauth.HashPassword(input.NewPassword)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not update account")
			return
		}
	}
	updated, err := h.accounts.UpdateAccount(r.Context(), id, user.AccountUpdate{Email: email, PasswordHash: passwordHash})
	if errors.Is(err, user.ErrEmailExists) {
		writeError(w, http.StatusConflict, "email already exists")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func (h *AuthHandler) deleteAccount(w http.ResponseWriter, r *http.Request, id int64) {
	var input struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if input.Username == "" {
		writeError(w, http.StatusBadRequest, "username is required")
		return
	}
	if err := h.accounts.DeleteAccount(r.Context(), id, input.Username); err != nil {
		if errors.Is(err, user.ErrForbidden) {
			writeError(w, http.StatusForbidden, "account deletion is not available")
			return
		}
		if errors.Is(err, user.ErrConfirmationMismatch) {
			writeError(w, http.StatusBadRequest, "username does not match")
			return
		}
		if errors.Is(err, user.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "user no longer exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not delete account")
		return
	}
	h.rankingEvents.publish()
	h.clearSessionCookies(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) PublicProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	idText := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/profiles/"), "/")
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	profile, err := h.accounts.ProfileByID(r.Context(), id)
	if errors.Is(err, user.ErrNotFound) {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load profile")
		return
	}
	viewerID, signedIn := h.optionalUserID(r)
	isOwner := signedIn && viewerID == profile.UserID
	isFriend := false
	if signedIn && !isOwner {
		isFriend, err = h.friends.AreFriends(r.Context(), viewerID, profile.UserID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not check friendship")
			return
		}
	}
	if !isOwner && profile.Visibility != user.VisibilityPublic {
		allowed := false
		if profile.Visibility == user.VisibilityFriendsOnly && signedIn {
			allowed, err = h.friends.AreFriends(r.Context(), viewerID, profile.UserID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not check profile access")
				return
			}
		}
		if !allowed {
			writeError(w, http.StatusForbidden, "this profile is not available to you")
			return
		}
	}
	stats, err := h.timeBanks.TimeBankStats(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load profile activity")
		return
	}
	ranking, err := h.rankings.Ranking(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load ranking")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"profile": profile, "stats": stats, "ranking": ranking, "is_owner": isOwner,
		"is_friend": isFriend, "can_request_friend": signedIn && !isOwner && !isFriend && profile.AllowFriendRequests,
	})
}
