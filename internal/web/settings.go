package web

import (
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
	libCount := len(config.Library().All())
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
