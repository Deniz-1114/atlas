package web

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/Deniz-1114/atlas/internal/auth"
	"github.com/Deniz-1114/atlas/internal/config"
	"github.com/Deniz-1114/atlas/internal/providers"
)

func (h *Handler) handleLibraryList(w http.ResponseWriter, r *http.Request) {
	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		items, err := auth.DB().GetUserLibrary(u.ID)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
		if items == nil {
			items = []config.LibraryItem{}
		}
		_ = json.NewEncoder(w).Encode(items)
		return
	}
	items := config.Library().All()
	_ = json.NewEncoder(w).Encode(items)
}

func (h *Handler) handleLibraryAdd(w http.ResponseWriter, r *http.Request) {
	var item config.LibraryItem
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
		return
	}
	if item.Title == "" || item.TMDBID <= 0 {
		http.Error(w, `{"error":"missing title or tmdb_id"}`, http.StatusBadRequest)
		return
	}
	if item.Type == "" {
		item.Type = "movie"
	}

	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		if err := auth.DB().AddUserLibraryItem(u.ID, item); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
		if saved, ok := auth.DB().GetUserLibraryItemByTMDB(u.ID, item.Type, item.TMDBID); ok {
			providers.PrewarmLibraryItemMetadata(r.Context(), saved)
			if len(saved.Seasons) > 0 {
				_ = auth.DB().UpdateUserItemSeasons(u.ID, saved.ID, saved.Seasons, saved.AltTitles)
			}
			item = *saved
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "item": item})
		return
	}

	if err := config.Library().Add(item); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	if saved, ok := config.Library().GetByTMDB(item.Type, item.TMDBID); ok {
		providers.PrewarmLibraryItemMetadata(r.Context(), &saved)
		item = saved
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "item": item})
}

func (h *Handler) handleLibraryRemove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID == "" {
		// Try query param
		body.ID = r.URL.Query().Get("id")
	}
	if body.ID == "" {
		http.Error(w, `{"error":"missing id"}`, http.StatusBadRequest)
		return
	}

	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		if err := auth.DB().RemoveUserLibraryItem(u.ID, body.ID); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "removed": body.ID})
		return
	}

	if err := config.Library().Remove(body.ID); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "removed": body.ID})
}

func (h *Handler) handleLibraryProvider(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID       string `json:"id"`
		Provider string `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID == "" {
		http.Error(w, `{"error":"missing id or provider"}`, http.StatusBadRequest)
		return
	}

	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		if err := auth.DB().UpdateUserProvider(u.ID, body.ID, body.Provider); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "provider": body.Provider})
		return
	}

	if err := config.Library().UpdateProvider(body.ID, body.Provider); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "provider": body.Provider})
}
