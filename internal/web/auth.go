package web

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/Deniz-1114/atlas/internal/auth"
)

func (h *Handler) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		http.Error(w, `{"error":"çok kullanıcılı mod aktif değil"}`, http.StatusBadRequest)
		return
	}
	if !h.cfg.AllowRegistration {
		http.Error(w, `{"error":"yeni kullanıcı kaydı şu anda kapalıdır"}`, http.StatusForbidden)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"geçersiz veri"}`, http.StatusBadRequest)
		return
	}
	u, err := auth.DB().Register(body.Username, body.Password)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusBadRequest)
		return
	}
	sess, err := auth.DB().CreateSession(u.ID)
	if err == nil {
		http.SetCookie(w, &http.Cookie{
			Name:     "atlas_session",
			Value:    sess.Token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   30 * 24 * 3600,
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"user": map[string]any{
			"id":       u.ID,
			"username": u.Username,
		},
		"token": sess.Token,
	})
}

func (h *Handler) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		http.Error(w, `{"error":"çok kullanıcılı mod aktif değil"}`, http.StatusBadRequest)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"geçersiz veri"}`, http.StatusBadRequest)
		return
	}
	u, err := auth.DB().Authenticate(body.Username, body.Password)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusUnauthorized)
		return
	}
	sess, err := auth.DB().CreateSession(u.ID)
	if err == nil {
		http.SetCookie(w, &http.Cookie{
			Name:     "atlas_session",
			Value:    sess.Token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   30 * 24 * 3600,
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"user": map[string]any{
			"id":       u.ID,
			"username": u.Username,
		},
		"token": sess.Token,
	})
}

func (h *Handler) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("atlas_session"); err == nil && c.Value != "" {
		_ = auth.DB().DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "atlas_session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (h *Handler) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"multi_user": false,
			"user":       map[string]string{"username": "local"},
		})
		return
	}
	u := auth.ExtractWebUser(r)
	if u == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"multi_user":     true,
			"user":           nil,
			"login_required": true,
		})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"multi_user": true,
		"user": map[string]any{
			"id":       u.ID,
			"username": u.Username,
		},
	})
}
