package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"example.com/pz9-auth/internal/core"
	"example.com/pz9-auth/internal/repo"
)

type AuthHandler struct {
	Users      *repo.UserRepo
	BcryptCost int
	dummyHash  []byte
}

func NewAuthHandler(
	users *repo.UserRepo,
	cost int,
) (*AuthHandler, error) {
	dummyHash, err := bcrypt.GenerateFromPassword(
		[]byte("dummy-password-for-timing-check"),
		cost,
	)
	if err != nil {
		return nil, err
	}

	return &AuthHandler{
		Users:      users,
		BcryptCost: cost,
		dummyHash:  dummyHash,
	}, nil
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type authResponse struct {
	Status string       `json:"status"`
	User   userResponse `json:"user"`
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !readJSON(w, r, &input) {
		return
	}

	input.Email = normalizeEmail(input.Email)

	if !validEmail(input.Email) {
		writeError(w, http.StatusBadRequest, "invalid_email")
		return
	}

	if utf8.RuneCountInString(input.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password_min_8_characters")
		return
	}

	if len(input.Password) > 72 {
		writeError(w, http.StatusBadRequest, "password_max_72_bytes")
		return
	}

	hash, err := bcrypt.GenerateFromPassword(
		[]byte(input.Password),
		h.BcryptCost,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "hash_failed")
		return
	}

	user := core.User{
		Email:        input.Email,
		PasswordHash: string(hash),
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	if err := h.Users.Create(ctx, &user); err != nil {
		if errors.Is(err, repo.ErrEmailTaken) {
			writeError(w, http.StatusConflict, "email_taken")
			return
		}

		writeError(w, http.StatusInternalServerError, "db_error")
		return
	}

	writeJSON(w, http.StatusCreated, authResponse{
		Status: "ok",
		User: userResponse{
			ID:    user.ID,
			Email: user.Email,
		},
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !readJSON(w, r, &input) {
		return
	}

	input.Email = normalizeEmail(input.Email)

	if input.Email == "" || input.Password == "" {
		writeError(w, http.StatusBadRequest, "email_and_password_required")
		return
	}

	if !validEmail(input.Email) {
		writeError(w, http.StatusBadRequest, "invalid_email")
		return
	}

	if len(input.Password) > 72 {
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	user, err := h.Users.ByEmail(ctx, input.Email)

	if errors.Is(err, repo.ErrUserNotFound) {
		// Выполняем bcrypt и для отсутствующего пользователя.
		_ = bcrypt.CompareHashAndPassword(
			h.dummyHash,
			[]byte(input.Password),
		)

		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, "db_error")
		return
	}

	if err := bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(input.Password),
	); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}

	writeJSON(w, http.StatusOK, authResponse{
		Status: "ok",
		User: userResponse{
			ID:    user.ID,
			Email: user.Email,
		},
	})
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validEmail(email string) bool {
	if email == "" || len(email) > 255 {
		return false
	}

	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return false
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return false
	}

	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{
		"error": message,
	})
}
