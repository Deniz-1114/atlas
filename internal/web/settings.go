package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Deniz-1114/atlas/internal/auth"
	"github.com/Deniz-1114/atlas/internal/config"
	"github.com/Deniz-1114/atlas/internal/live"
	"github.com/Deniz-1114/atlas/internal/media"
	"github.com/Deniz-1114/atlas/internal/providers"
	"github.com/Deniz-1114/atlas/internal/vfs"
)

func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	libCount := len(h.lib().All())
	var curUser *auth.User
	if h.cfg.MultiUser {
		curUser = auth.ExtractWebUser(r)
		if curUser != nil {
			items, _ := auth.DB().GetUserLibrary(curUser.ID)
			libCount = len(items)
		} else {
			libCount = 0
		}
	}
	lan := config.DetectLANAddressesWithScheme(h.cfg.Port, h.cfg.TLSEnabled)
	liveCount := len(live.GetChannels(r.Context()))
	localMediaCount := len(media.ListItems(""))
	radioCount := media.CountEnabledRadioStations()
	resp := map[string]any{
		"status":               "ok",
		"version":              config.AppVersion,
		"tls_enabled":          h.cfg.TLSEnabled,
		"admin_token_required": h.cfg.AdminTokenActive,
		"apple_silicon":        true,
		"providers_count":      providers.Count(),
		"library_count":        libCount,
		"live_channels_count":  liveCount,
		"local_media_count":    localMediaCount,
		"radio_stations_count": radioCount,
		"webdav_root":          lan.PrimaryURL + "/dav/",
		"live_webdav_root":     lan.PrimaryURL + "/dav/" + vfs.FolderLiveTV + "/",
		"playlist_url":         lan.PrimaryURL + "/playlist.m3u",
		"live_playlist_url":    lan.PrimaryURL + "/live.m3u",
		"media_playlist_url":   lan.PrimaryURL + "/media.m3u",
		"radio_playlist_url":   lan.PrimaryURL + "/radio.m3u",
		"lan":                  lan,
		"multi_user":           h.cfg.MultiUser,
		"ui_prefs":             GetDefaultUIPrefs(),
	}
	for key, value := range currentBuildMetadata() {
		resp[key] = value
	}
	if curUser != nil {
		resp["user"] = map[string]any{
			"id":       curUser.ID,
			"username": curUser.Username,
		}
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func currentBuildMetadata() map[string]any {
	metadata := map[string]any{}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return metadata
	}
	metadata["go_version"] = info.GoVersion
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			metadata["build_revision"] = setting.Value
		case "vcs.time":
			metadata["build_time"] = setting.Value
		case "vcs.modified":
			metadata["build_modified"] = setting.Value == "true"
		}
	}
	return metadata
}

func (h *Handler) backupDataDir() string {
	if h.cfg != nil && strings.TrimSpace(h.cfg.LibraryPath) != "" {
		return filepath.Dir(h.cfg.LibraryPath)
	}
	return ""
}

func (h *Handler) handleUIPrefsGet(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"prefs":  GetDefaultUIPrefs(),
	})
}

func (h *Handler) handleUIPrefsUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4*1024)
	var body UIPrefs
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid ui prefs json"})
		return
	}
	saved := SetDefaultUIPrefs(body.Theme, body.Palette, body.Lang)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"prefs":  saved,
	})
}

func (h *Handler) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	bundle, err := live.ExportBackupBundle(h.backupDataDir())
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if r.URL.Query().Get("download") == "1" {
		fname := fmt.Sprintf("atlas-server-backup-%s.json", time.Now().UTC().Format("20060102"))
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(bundle)
}

func (h *Handler) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 18*1024*1024)
	var bundle live.ServerBackupBundle
	if err := json.NewDecoder(r.Body).Decode(&bundle); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz yedek JSON dosyası"})
		return
	}
	summary, err := live.ImportBackupBundle(h.backupDataDir(), bundle)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if summary.RadioStationsRestored {
		media.SetDataDir(h.backupDataDir())
		media.ReloadRadioState()
	}
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":    "ok",
		"restored":  summary,
		"config":    live.GetExtraSourcesConfig(),
		"stats":     stats,
		"presets":   live.BuiltinExtraSources(),
		"scheduler": live.GetSchedulerStatus(),
		"prefs":     live.GetChannelPrefsSummary(),
	})
}

// handleProfileUpdate updates the current user's profile (password change).
// PUT /api/auth/me with { "current_password": "...", "new_password": "..." }
func (h *Handler) handleProfileUpdate(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		http.Error(w, `{"error":"çok kullanıcılı mod aktif değil"}`, http.StatusBadRequest)
		return
	}
	u := auth.ExtractWebUser(r)
	if u == nil {
		http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
		return
	}
	if body.NewPassword == "" || len(body.NewPassword) < 4 {
		http.Error(w, `{"error":"yeni şifre en az 4 karakter olmalıdır"}`, http.StatusBadRequest)
		return
	}
	// Verify current password
	if _, err := h.db().Authenticate(u.Username, body.CurrentPassword); err != nil {
		http.Error(w, `{"error":"mevcut şifre hatalı"}`, http.StatusUnauthorized)
		return
	}
	if err := auth.DB().UpdateUserPassword(u.ID, body.NewPassword); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "message": "şifre güncellendi"})
}

// handleProvidersHealth returns per-provider health status.
// GET /api/providers/health
func (h *Handler) handleProvidersHealth(w http.ResponseWriter, r *http.Request) {
	all := providers.All()
	type ProvHealth struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}
	var list []ProvHealth
	for _, p := range all {
		entry := ProvHealth{ID: p.ID(), Name: p.Name(), OK: true}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		_, err := p.GetCatalog(ctx, 1)
		cancel()
		if err != nil {
			entry.OK = false
			entry.Error = err.Error()
		}
		list = append(list, entry)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "providers": list})
}

// handleLibraryExport exports the current user's library as JSON.
// GET /api/library/export
func (h *Handler) handleLibraryExport(w http.ResponseWriter, r *http.Request) {
	var items []config.LibraryItem
	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		var err error
		items, err = auth.DB().GetUserLibrary(u.ID)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
	} else {
		items = h.lib().All()
	}
	if items == nil {
		items = []config.LibraryItem{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="atlas-library-export.json"`)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"exported_at": time.Now().UTC().Format(time.RFC3339),
		"version":     config.AppVersion,
		"items":       items,
	})
}

// handleLibraryImport imports a library from JSON.
// POST /api/library/import with { "items": [...] }
func (h *Handler) handleLibraryImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024*1024)
	var body struct {
		Items []config.LibraryItem `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
		return
	}
	var imported, skipped int
	for _, item := range body.Items {
		if item.Title == "" || item.TMDBID <= 0 {
			skipped++
			continue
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
				skipped++
				continue
			}
		} else {
			if err := h.lib().Add(item); err != nil {
				skipped++
				continue
			}
		}
		imported++
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"imported": imported,
		"skipped":  skipped,
	})
}

// handleWatchProgressList returns the current user's watch progress list.
// GET /api/library/watch-progress
func (h *Handler) handleWatchProgressList(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		http.Error(w, `{"error":"çok kullanıcılı mod aktif değil"}`, http.StatusBadRequest)
		return
	}
	u := auth.ExtractWebUser(r)
	if u == nil {
		http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
		return
	}
	items, err := auth.DB().GetUserWatchProgressList(u.ID)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []auth.WatchProgress{}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"items":  items,
	})
}

// handleWatchProgressUpsert inserts or updates watch progress for an item.
// POST /api/library/watch-progress with { tmdb_id, media_type, season, episode, progress_seconds, duration_seconds }
func (h *Handler) handleWatchProgressUpsert(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		http.Error(w, `{"error":"çok kullanıcılı mod aktif değil"}`, http.StatusBadRequest)
		return
	}
	u := auth.ExtractWebUser(r)
	if u == nil {
		http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
		return
	}
	var body struct {
		TMDBID          int    `json:"tmdb_id"`
		MediaType       string `json:"media_type"`
		Season          int    `json:"season"`
		Episode         int    `json:"episode"`
		ProgressSeconds int    `json:"progress_seconds"`
		DurationSeconds int    `json:"duration_seconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
		return
	}
	if body.TMDBID <= 0 || body.MediaType == "" {
		http.Error(w, `{"error":"missing tmdb_id or media_type"}`, http.StatusBadRequest)
		return
	}
	if body.Season <= 0 {
		body.Season = 1
	}
	if body.Episode <= 0 {
		body.Episode = 1
	}
	wp := &auth.WatchProgress{
		UserID:           u.ID,
		TMDBID:           body.TMDBID,
		MediaType:        body.MediaType,
		Season:           body.Season,
		Episode:          body.Episode,
		ProgressSeconds:  body.ProgressSeconds,
		DurationSeconds:  body.DurationSeconds,
		LastWatchedAt:    time.Now(),
	}
	if err := auth.DB().UpsertUserWatchProgress(wp); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
}
