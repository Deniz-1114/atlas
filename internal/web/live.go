package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Deniz-1114/atlas/internal/live"
)

// liveLogoAllowedHosts are the hosts the Bulgarian logo table points at. The
// endpoint is restricted to them so it can never be used to fetch arbitrary URLs.
var liveLogoAllowedHosts = map[string]bool{
	"i.imgur.com":                true,
	"i.postimg.cc":               true,
	"i.ibb.co":                   true,
	"upload.wikimedia.org":       true,
	"thumb.wikimedia.org":        true,
	"static.wikia.nocookie.net":  true,
	"rmtv.bg":                    true,
	"tvsb.bg":                    true,
}

func (h *Handler) handleLiveChannels(w http.ResponseWriter, r *http.Request) {
	includeHidden := r.URL.Query().Get("include_hidden") == "1" || strings.EqualFold(r.URL.Query().Get("include_hidden"), "true")
	rawChannels := live.GetChannels(r.Context())
	channels := live.ApplyChannelPrefs(rawChannels, includeHidden)
	prefsSummary := live.GetChannelPrefsSummary()

	groupOrder := make([]string, 0, 12)
	groupCounts := make(map[string]int)
	for _, ch := range channels {
		if _, exists := groupCounts[ch.CleanGroup]; !exists {
			groupOrder = append(groupOrder, ch.CleanGroup)
		}
		groupCounts[ch.CleanGroup]++
	}
	type groupInfo struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	groups := make([]groupInfo, 0, len(groupOrder))
	for _, g := range groupOrder {
		groups = append(groups, groupInfo{Name: g, Count: groupCounts[g]})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "ok",
		"total":          len(channels),
		"total_raw":      len(rawChannels),
		"hidden_count":   prefsSummary.HiddenCount,
		"favorite_count": prefsSummary.FavoriteCount,
		"renamed_count":  prefsSummary.RenamedCount,
		"groups":         groups,
		"channels":       channels,
	})
}

func (h *Handler) handleLiveSources(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		http.Error(w, `{"error":"missing id parameter"}`, http.StatusBadRequest)
		return
	}
	ch, sources := h.getLiveManager().DiscoverChannelSources(r.Context(), id)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"channel": ch,
		"sources": sources,
	})
}

func (h *Handler) handleLiveExtraSources(w http.ResponseWriter, r *http.Request) {
	_ = live.GetChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      "ok",
		"config":      live.GetExtraSourcesConfig(),
		"stats":       live.GetCatalogStats(),
		"presets":     live.BuiltinExtraSources(),
		"epg_regions": live.BuiltinEPGRegions(),
		"epg_status":  live.GetEPGStatus(),
		"scheduler":   live.GetSchedulerStatus(),
		"prefs":       live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLiveReload(w http.ResponseWriter, r *http.Request) {
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"stats":  stats,
	})
}

func (h *Handler) handleLiveExtraSourcesUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512*1024)
	var cfg live.ExtraSourcesConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz JSON yapılandırması"})
		return
	}
	for i := range cfg.CustomSources {
		if cfg.CustomSources[i].Kind == "" {
			cfg.CustomSources[i].Kind = "url"
		}
		if cfg.CustomSources[i].Kind == "url" && !live.IsValidExtraHTTPURL(cfg.CustomSources[i].URL) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz http:// veya https:// liste adresi"})
			return
		}
	}
	for _, eu := range cfg.CustomEPGURLs {
		if !live.IsValidExtraHTTPURL(eu) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz http:// veya https:// EPG adresi"})
			return
		}
	}
	if err := live.SetExtraSourcesConfig(cfg); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      "ok",
		"config":      live.GetExtraSourcesConfig(),
		"stats":       stats,
		"presets":     live.BuiltinExtraSources(),
		"epg_regions": live.BuiltinEPGRegions(),
		"epg_status":  live.GetEPGStatus(),
		"scheduler":   live.GetSchedulerStatus(),
		"prefs":       live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLiveExtraSourcesUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 7*1024*1024)
	var payload struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Dosya okunamadı veya 6 MB sınırını aşıyor"})
		return
	}
	src, err := live.SaveCustomM3UFile(payload.Name, payload.Content)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	cfg := live.GetExtraSourcesConfig()
	cfg.CustomSources = append(cfg.CustomSources, src)
	if err := live.SetExtraSourcesConfig(cfg); err != nil {
		live.DeleteCustomM3UFile(src.FileName)
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"source":  src,
		"config":  live.GetExtraSourcesConfig(),
		"stats":   stats,
		"presets": live.BuiltinExtraSources(),
	})
}

func (h *Handler) handleLiveExtraSourcesDelete(w http.ResponseWriter, r *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Eksik liste kimliği"})
		return
	}
	cfg, removed, err := live.RemoveCustomSourceByID(id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if !removed {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Liste bulunamadı"})
		return
	}
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"config":  cfg,
		"stats":   stats,
		"presets": live.BuiltinExtraSources(),
	})
}

// handleLiveLogo serves a channel logo through our own origin (/live/logo?id=...),
// so M3U players are not made to hot-link third-party image hosts. Anything that
// is not an allow-listed http(s) image URL falls back to a transparent 1x1 PNG.
func (h *Handler) handleLiveLogo(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		id = strings.TrimSpace(r.URL.Query().Get("channel"))
	}

	logoURL := ""
	if id != "" {
		for _, ch := range live.GetVisibleChannels(r.Context()) {
			if strings.EqualFold(ch.ID, id) || (!strings.HasPrefix(id, "tv:") && strings.EqualFold(ch.ID, "tv:"+id)) {
				logoURL = strings.TrimSpace(ch.Logo)
				break
			}
		}
	}

	if u, err := url.Parse(logoURL); err == nil && u.Host != "" && liveLogoAllowedHosts[strings.ToLower(u.Hostname())] {
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err == nil {
			req.Header.Set("User-Agent", h.cfg.UserAgent)
			req.Header.Set("Accept", "image/*")
			if resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req); err == nil {
				defer resp.Body.Close()
				ct := resp.Header.Get("Content-Type")
				if resp.StatusCode == http.StatusOK && strings.HasPrefix(ct, "image/") {
					w.Header().Set("Content-Type", ct)
					w.Header().Set("Cache-Control", "public, max-age=86400")
					w.Header().Set("Access-Control-Allow-Origin", "*")
					w.WriteHeader(http.StatusOK)
					if r.Method != http.MethodHead {
						_, _ = io.Copy(w, io.LimitReader(resp.Body, 2*1024*1024))
					}
					return
				}
			}
		}
	}

	// 1x1 transparent PNG keeps channel grids tidy when a logo is unavailable.
	blank, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(blank)
	}
}

func (h *Handler) handleLiveHealth(w http.ResponseWriter, r *http.Request) {
	channels := live.GetChannels(r.Context())
	snap := live.GetStreamHealthSnapshot()
	channelHealth := live.BuildChannelHealthMap(channels)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "ok",
		"summary":        snap.Summary,
		"channel_health": channelHealth,
	})
}

func (h *Handler) handleLiveHealthCheck(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
	summary := live.StartStreamHealthCheck(force)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"summary": summary,
	})
}

func (h *Handler) handleLivePrefsList(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"summary": live.GetChannelPrefsSummary(),
		"prefs":   live.GetChannelPrefs(),
	})
}

func (h *Handler) handleLivePrefUpdate(w http.ResponseWriter, r *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Eksik kanal kimliği"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	var pref live.ChannelPref
	if err := json.NewDecoder(r.Body).Decode(&pref); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz kanal tercihi JSON verisi"})
		return
	}
	saved, err := live.UpdateChannelPref(id, pref)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"id":      id,
		"pref":    saved,
		"summary": live.GetChannelPrefsSummary(),
	})
}

// handleClients reports which players are connected to the server and what they
// have been asking for. Read-only: it is a view of live.NoteClientRequest state.
func (h *Handler) handleClients(w http.ResponseWriter, r *http.Request) {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("reset")), "1") && r.Method == http.MethodPost {
		live.ResetClients()
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"clients": live.GetClientsSnapshot(),
	})
}

// handleLiveChannelSources lists the stream URLs a channel carries, which is what
// the app's per-channel source picker shows. The pinned one is first and flagged.
func (h *Handler) handleLiveChannelSources(w http.ResponseWriter, r *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Eksik kanal kimliği"})
		return
	}
	ch := live.FindChannel(r.Context(), id)
	if ch == nil {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Kanal bulunamadı"})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   "ok",
		"id":       ch.ID,
		"name":     ch.Name,
		"preferred": ch.PreferredSource,
		"sources":  live.ChannelSourceChoices(*ch),
	})
}

func (h *Handler) handleLivePrefDelete(w http.ResponseWriter, r *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Eksik kanal kimliği"})
		return
	}
	if err := live.DeleteChannelPref(id); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"summary": live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLivePrefsBulk(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	var payload struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz istek"})
		return
	}
	act := strings.ToLower(strings.TrimSpace(payload.Action))
	if act != "hide_geo" && act != "hide_dead" && act != "unhide_all" && act != "reset_all" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Desteklenmeyen toplu işlem"})
		return
	}
	channels := live.GetChannels(r.Context())
	affected, err := live.ApplyBulkChannelPrefAction(channels, act)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   "ok",
		"affected": affected,
		"summary":  live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLiveEPGStatus(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"epg":     live.GetEPGStatus(),
		"regions": live.BuiltinEPGRegions(),
	})
}

func (h *Handler) handleLiveEPGRefresh(w http.ResponseWriter, r *http.Request) {
	st := live.RefreshEPG(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"epg":    st,
	})
}

func (h *Handler) handleLiveSchedulerStatus(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":    "ok",
		"scheduler": live.GetSchedulerStatus(),
	})
}
