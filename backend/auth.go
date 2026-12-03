package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	passwordIterations = 600000
	dummyPasswordHash  = "+wP4rwsKr9WSSzaGvzSiFg==:5d0fMckoxqOaHi11jiUojN3yc1o1hElkkapdABnCokk="
)

type user struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	LocationID   int64  `json:"location_id"`
	LocationName string `json:"location_name"`
}

const selectUser = `
	SELECT u.id, u.name, u.email, u.role, u.location_id, l.name
	FROM users u JOIN locations l ON l.id = u.location_id`

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	if input.Email == "" || len(input.Email) > 254 || input.Password == "" || len(input.Password) > 256 {
		invalidCredentials(w)
		return
	}
	var actor user
	var passwordHash string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT u.id, u.name, u.email, u.role, u.location_id, l.name, u.password_hash
		FROM users u JOIN locations l ON l.id = u.location_id
		WHERE u.email = $1`, input.Email).Scan(
		&actor.ID, &actor.Name, &actor.Email, &actor.Role, &actor.LocationID, &actor.LocationName, &passwordHash,
	)
	if errors.Is(err, sql.ErrNoRows) {
		verifyPassword(input.Password, dummyPasswordHash)
		invalidCredentials(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if !verifyPassword(input.Password, passwordHash) {
		invalidCredentials(w)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Token string `json:"token"`
		User  user   `json:"user"`
	}{Token: s.token(actor.ID), User: actor})
}

func invalidCredentials(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email atau kata sandi salah.")
}

func verifyPassword(password string, passwordHash string) bool {
	encodedSalt, encodedKey, valid := strings.Cut(passwordHash, ":")
	if !valid {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(encodedSalt)
	if err != nil || len(salt) != 16 {
		return false
	}
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || len(key) != sha256.Size {
		return false
	}
	derivedKey, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, sha256.Size)
	return err == nil && subtle.ConstantTimeCompare(derivedKey, key) == 1
}

func (s *server) token(userID int64) string {
	expires := time.Now().Add(12 * time.Hour).Unix()
	payload := []byte(strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(expires, 10))
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(s.sign(payload))
}

func (s *server) sign(payload []byte) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write(payload)
	return mac.Sum(nil)
}

func (s *server) sessionUser(authorization string) (int64, bool) {
	scheme, token, valid := strings.Cut(authorization, " ")
	if !valid || !strings.EqualFold(scheme, "Bearer") || len(token) > 256 {
		return 0, false
	}
	encodedPayload, encodedSignature, valid := strings.Cut(token, ".")
	if !valid {
		return 0, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return 0, false
	}
	signature, err := base64.RawURLEncoding.DecodeString(encodedSignature)
	if err != nil || !hmac.Equal(signature, s.sign(payload)) {
		return 0, false
	}
	userID, expiration, valid := strings.Cut(string(payload), ":")
	if !valid {
		return 0, false
	}
	id, err := strconv.ParseInt(userID, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	expires, err := strconv.ParseInt(expiration, 10, 64)
	return id, err == nil && expires > time.Now().Unix()
}

func (s *server) authenticated(handler func(http.ResponseWriter, *http.Request, user)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, valid := s.sessionUser(r.Header.Get("Authorization"))
		if !valid {
			unauthenticated(w)
			return
		}
		var actor user
		err := s.db.QueryRowContext(r.Context(), selectUser+` WHERE u.id = $1`, userID).Scan(
			&actor.ID, &actor.Name, &actor.Email, &actor.Role, &actor.LocationID, &actor.LocationName,
		)
		if errors.Is(err, sql.ErrNoRows) {
			unauthenticated(w)
			return
		}
		if err != nil {
			internalError(w, err)
			return
		}
		handler(w, r, actor)
	}
}

func unauthenticated(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, "unauthenticated", "Silakan masuk kembali.")
}

func (s *server) me(w http.ResponseWriter, _ *http.Request, actor user) {
	writeJSON(w, http.StatusOK, struct {
		User user `json:"user"`
	}{User: actor})
}
