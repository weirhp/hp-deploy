package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	u, hash, err := a.getUserWithHash(in.Username)
	if err != nil || !u.IsActive || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		writeError(w, 401, "用户名或密码错误")
		return
	}
	token, err := a.signToken(u.ID)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	a.audit(&u.ID, "login", "auth", nil)
	writeJSON(w, 200, map[string]any{"access_token": token, "token_type": "bearer", "must_change_password": u.MustChangePassword, "user": a.userOut(u.ID)})
}

func (a *app) changePassword(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	_, hash, err := a.getUserWithHash(u.Username)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.OldPassword)) != nil {
		writeError(w, 400, "当前密码不正确")
		return
	}
	if len(in.NewPassword) < 8 {
		writeError(w, 400, "新密码至少 8 位")
		return
	}
	newHash, _ := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
	_, _ = a.db.Exec(`UPDATE users SET password_hash=?, must_change_password=0, updated_at=CURRENT_TIMESTAMP WHERE id=?`, string(newHash), u.ID)
	a.audit(&u.ID, "change_password", "users", map[string]any{"user_id": u.ID})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) ok(w http.ResponseWriter, r *http.Request, u user) {
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) requireActor(next func(http.ResponseWriter, *http.Request, actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if key := r.Header.Get("X-HP-Deploy-Key"); key != "" {
			id, ok := a.apiKeyID(key)
			if !ok {
				writeError(w, 401, "Invalid API key")
				return
			}
			next(w, r, actor{apiKey: &id})
			return
		}
		u, ok := a.currentUser(w, r)
		if ok {
			next(w, r, actor{user: &u})
		}
	}
}

func (a *app) requireUser(next func(http.ResponseWriter, *http.Request, user)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.currentUser(w, r)
		if ok {
			next(w, r, u)
		}
	}
}

func (a *app) requireAdmin(next func(http.ResponseWriter, *http.Request, user)) http.HandlerFunc {
	return a.requireUser(func(w http.ResponseWriter, r *http.Request, u user) {
		if u.Role != "admin" {
			writeError(w, 403, "Admin required")
			return
		}
		next(w, r, u)
	})
}

func (a *app) currentUser(w http.ResponseWriter, r *http.Request) (user, bool) {
	auth := r.Header.Get("Authorization")
	if token := r.URL.Query().Get("token"); token != "" && auth == "" {
		auth = "Bearer " + token
	}
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		writeError(w, 401, "Not authenticated")
		return user{}, false
	}
	id, err := a.verifyToken(strings.TrimSpace(auth[7:]))
	if err != nil {
		writeError(w, 401, "Not authenticated")
		return user{}, false
	}
	u, err := a.getUserByID(id)
	if err != nil || !u.IsActive {
		writeError(w, 401, "Not authenticated")
		return user{}, false
	}
	return u, true
}

func (a *app) userFromRequest(r *http.Request) (user, error) {
	auth := r.Header.Get("Authorization")
	if token := r.URL.Query().Get("token"); token != "" && auth == "" {
		auth = "Bearer " + token
	}
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return user{}, errors.New("not authenticated")
	}
	id, err := a.verifyToken(strings.TrimSpace(auth[7:]))
	if err != nil {
		return user{}, err
	}
	u, err := a.getUserByID(id)
	if err != nil || !u.IsActive {
		return user{}, errors.New("not authenticated")
	}
	return u, nil
}

func (a *app) signToken(userID int) (string, error) {
	header, _ := json.Marshal(map[string]any{"alg": "HS256", "typ": "JWT"})
	payload, _ := json.Marshal(map[string]any{"sub": strconv.Itoa(userID), "exp": time.Now().Add(24 * time.Hour).Unix()})
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, a.jwtSecret)
	mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (a *app) verifyToken(token string) (int, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, errors.New("bad token")
	}
	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, a.jwtSecret)
	mac.Write([]byte(unsigned))
	got, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(got, mac.Sum(nil)) {
		return 0, errors.New("bad signature")
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, err
	}
	var payload struct {
		Sub string `json:"sub"`
		Exp int64  `json:"exp"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0, err
	}
	if payload.Exp > 0 && time.Now().Unix() > payload.Exp {
		return 0, errors.New("expired")
	}
	return strconv.Atoi(payload.Sub)
}

func (a *app) apiKeyID(key string) (int, bool) {
	hash := sha256.Sum256([]byte(key))
	var id int
	err := a.db.QueryRow(`SELECT id FROM api_keys WHERE key_hash=? AND is_active=1`, hex.EncodeToString(hash[:])).Scan(&id)
	if err == nil {
		_, _ = a.db.Exec(`UPDATE api_keys SET last_used_at=CURRENT_TIMESTAMP WHERE id=?`, id)
		return id, true
	}
	return 0, false
}

func (a *app) getUserWithHash(username string) (user, string, error) {
	var u user
	var hash string
	err := a.db.QueryRow(`SELECT id, username, password_hash, role, is_active, must_change_password FROM users WHERE username=?`, username).Scan(&u.ID, &u.Username, &hash, &u.Role, &u.IsActive, &u.MustChangePassword)
	return u, hash, err
}

func (a *app) getUserByID(id int) (user, error) {
	var u user
	err := a.db.QueryRow(`SELECT id, username, role, is_active, must_change_password FROM users WHERE id=?`, id).Scan(&u.ID, &u.Username, &u.Role, &u.IsActive, &u.MustChangePassword)
	return u, err
}
