package main

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var loginPattern = regexp.MustCompile(`^[a-z0-9_.-]{3,40}$`)

type user struct {
	ID          string    `json:"id"`
	Login       string    `json:"login"`
	DisplayName string    `json:"displayName"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
type claims struct {
	Sub string `json:"sub"`
	SID string `json:"sid"`
	Exp int64  `json:"exp"`
}
type session struct {
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(salt) + "." + base64.RawStdEncoding.EncodeToString(key), nil
}
func verifyPassword(password, encoded string) bool {
	p := strings.Split(encoded, ".")
	if len(p) != 2 {
		return false
	}
	salt, e1 := base64.RawStdEncoding.DecodeString(p[0])
	want, e2 := base64.RawStdEncoding.DecodeString(p[1])
	if e1 != nil || e2 != nil || len(salt) != 16 || len(want) != 32 {
		return false
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	return err == nil && subtle.ConstantTimeCompare(want, key) == 1
}
func tokenDigest(s string) string { d := sha256.Sum256([]byte(s)); return hex.EncodeToString(d[:]) }
func randomToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func (a *App) signAccess(c claims) string {
	data, _ := json.Marshal(c)
	unsigned := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9." + base64.RawURLEncoding.EncodeToString(data)
	mac := hmac.New(sha256.New, []byte(a.cfg.JWTSecret))
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (a *App) decodeAccess(token string) (claims, error) {
	p := strings.Split(token, ".")
	if len(p) != 3 || p[0] != "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9" {
		return claims{}, fail(401, "Недействующая сессия")
	}
	mac := hmac.New(sha256.New, []byte(a.cfg.JWTSecret))
	_, _ = mac.Write([]byte(p[0] + "." + p[1]))
	sig, err := base64.RawURLEncoding.DecodeString(p[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return claims{}, fail(401, "Недействующая сессия")
	}
	data, err := base64.RawURLEncoding.DecodeString(p[1])
	if err != nil {
		return claims{}, fail(401, "Недействующая сессия")
	}
	var c claims
	if json.Unmarshal(data, &c) != nil || c.Sub == "" || c.SID == "" || c.Exp <= time.Now().Unix() {
		return claims{}, fail(401, "Сессия истекла. Войдите снова")
	}
	return c, nil
}
func (a *App) currentUser(r *http.Request) (claims, error) {
	return a.currentUserFrom(r, a.db)
}

func (a *App) currentUserFrom(r *http.Request, q querier) (claims, error) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" {
		if c, err := r.Cookie("access_token"); err == nil {
			token = c.Value
		}
	}
	c, err := a.decodeAccess(token)
	if err != nil {
		return claims{}, err
	}
	var exists bool
	if err = q.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=$1 AND user_id=$2 AND access_expires_at>now() AND refresh_expires_at>now())`, c.SID, c.Sub).Scan(&exists); err != nil {
		return claims{}, err
	}
	if !exists {
		return claims{}, fail(401, "Сессия отозвана. Войдите снова")
	}
	*r = *r.WithContext(context.WithValue(r.Context(), userKey, c.Sub))
	return c, nil
}

func (a *App) makeSession(ctx context.Context, tx *sql.Tx, userID string) (session, error) {
	sid, refresh := randomID(), randomToken()
	expiry := time.Now().UTC().Add(a.cfg.AccessTTL)
	_, err := tx.ExecContext(ctx, `INSERT INTO sessions(id,user_id,refresh_digest,access_expires_at,refresh_expires_at) VALUES($1,$2,$3,$4,$5)`, sid, userID, tokenDigest(refresh), expiry, time.Now().UTC().Add(a.cfg.RefreshTTL))
	return session{a.signAccess(claims{userID, sid, expiry.Unix()}), refresh, expiry}, err
}
func (a *App) setSession(w http.ResponseWriter, s session) {
	for _, c := range []*http.Cookie{
		{Name: "access_token", Value: s.AccessToken, Path: "/", MaxAge: int(a.cfg.AccessTTL.Seconds())},
		{Name: "refresh_token", Value: s.RefreshToken, Path: "/", MaxAge: int(a.cfg.RefreshTTL.Seconds())},
	} {
		c.HttpOnly = true
		c.Secure = a.cfg.SecureCookies
		c.SameSite = http.SameSiteStrictMode
		http.SetCookie(w, c)
	}
}
func (a *App) clearSession(w http.ResponseWriter) {
	for _, name := range []string{"access_token", "refresh_token"} {
		http.SetCookie(w, &http.Cookie{Name: name, Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.cfg.SecureCookies, SameSite: http.SameSiteStrictMode})
	}
}
func refreshInput(r *http.Request) (string, error) {
	if c, err := r.Cookie("refresh_token"); err == nil {
		return c.Value, nil
	}
	var req struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := readJSON(r, &req); err != nil {
		return "", err
	}
	return req.RefreshToken, nil
}
func (a *App) register(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Login       string `json:"login"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	req.Login = strings.ToLower(strings.TrimSpace(req.Login))
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if !loginPattern.MatchString(req.Login) {
		return fail(422, "Логин: 3–40 латинских букв, цифр или _.-")
	}
	if len(req.Password) < 8 || len(req.Password) > 256 {
		return fail(422, "Пароль: от 8 до 256 байт")
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Login
	}
	if utf8.RuneCountInString(req.DisplayName) > 80 {
		return fail(422, "Имя: не более 80 символов")
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		return err
	}
	u := user{ID: randomID(), Login: req.Login, DisplayName: req.DisplayName}
	err = a.db.QueryRowContext(r.Context(), `INSERT INTO users(id,login,display_name,password_hash) VALUES($1,$2,$3,$4) RETURNING created_at,updated_at`, u.ID, u.Login, u.DisplayName, hash).Scan(&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return err
	}
	writeJSON(w, 201, u)
	return nil
}
func (a *App) login(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if len(req.Password) > 256 {
		return fail(401, "Неверный логин или пароль")
	}
	var id, hash string
	err := a.db.QueryRowContext(r.Context(), `SELECT id,password_hash FROM users WHERE login=$1`, strings.ToLower(strings.TrimSpace(req.Login))).Scan(&id, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		hash = "MDEyMzQ1Njc4OWFiY2RlZg.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	}
	if !verifyPassword(req.Password, hash) || id == "" {
		return fail(401, "Неверный логин или пароль")
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	s, err := a.makeSession(r.Context(), tx, id)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	a.setSession(w, s)
	writeJSON(w, 200, s)
	return nil
}
func (a *App) refresh(w http.ResponseWriter, r *http.Request) error {
	token, err := refreshInput(r)
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var id string
	// DELETE RETURNING serializes concurrent refreshes; old access is revoked atomically.
	err = tx.QueryRowContext(r.Context(), `DELETE FROM sessions WHERE refresh_digest=$1 AND refresh_expires_at>now() RETURNING user_id`, tokenDigest(token)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		// Another tab may already have set fresh cookies for this session.
		return fail(401, "Refresh-сессия истекла или отозвана")
	}
	if err != nil {
		return err
	}
	s, err := a.makeSession(r.Context(), tx, id)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	a.setSession(w, s)
	writeJSON(w, 200, s)
	return nil
}
func (a *App) logout(w http.ResponseWriter, r *http.Request) error {
	c, err := a.currentUser(r)
	if err == nil {
		_, err = a.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE id=$1`, c.SID)
	} else {
		var ae *apiError
		if !errors.As(err, &ae) || ae.status != http.StatusUnauthorized {
			return err
		}
		err = nil
		if cookie, cookieErr := r.Cookie("refresh_token"); cookieErr == nil {
			_, err = a.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE refresh_digest=$1`, tokenDigest(cookie.Value))
		}
	}
	if err != nil {
		return err
	}
	a.clearSession(w)
	writeJSON(w, 204, nil)
	return nil
}
func (a *App) profile(w http.ResponseWriter, r *http.Request) error {
	c, err := a.currentUser(r)
	if err != nil {
		return err
	}
	if r.Method == "DELETE" {
		var req struct {
			Password string `json:"password"`
			Confirm  bool   `json:"confirm"`
		}
		if err = readJSON(r, &req); err != nil {
			return err
		}
		if !req.Confirm {
			return fail(422, "Подтвердите удаление учётной записи")
		}
		var hash string
		if err = a.db.QueryRowContext(r.Context(), `SELECT password_hash FROM users WHERE id=$1`, c.Sub).Scan(&hash); err != nil {
			return err
		}
		if len(req.Password) > 256 || !verifyPassword(req.Password, hash) {
			return fail(401, "Неверный пароль")
		}
		if _, err = a.db.ExecContext(r.Context(), `DELETE FROM users WHERE id=$1`, c.Sub); err != nil {
			return err
		}
		a.clearSession(w)
		writeJSON(w, 204, nil)
		return nil
	}
	if r.Method == "PATCH" {
		var req struct {
			DisplayName string `json:"displayName"`
		}
		if err = readJSON(r, &req); err != nil {
			return err
		}
		req.DisplayName = strings.TrimSpace(req.DisplayName)
		if req.DisplayName == "" || utf8.RuneCountInString(req.DisplayName) > 80 {
			return fail(422, "Имя должно содержать 1–80 символов")
		}
		if _, err = a.db.ExecContext(r.Context(), `UPDATE users SET display_name=$1,updated_at=now() WHERE id=$2`, req.DisplayName, c.Sub); err != nil {
			return err
		}
	}
	var u user
	if err = a.db.QueryRowContext(r.Context(), `SELECT id,login,display_name,created_at,updated_at FROM users WHERE id=$1`, c.Sub).Scan(&u.ID, &u.Login, &u.DisplayName, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return err
	}
	writeJSON(w, 200, u)
	return nil
}
