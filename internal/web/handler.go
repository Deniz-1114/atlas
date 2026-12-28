package web

import (
	"net/http"
	_ "embed"
	"strings"
	"sync"

	"github.com/Deniz-1114/atlas/internal/auth"
	"github.com/Deniz-1114/atlas/internal/config"
	"github.com/Deniz-1114/atlas/internal/live"
	"github.com/Deniz-1114/atlas/internal/stream"
	"github.com/Deniz-1114/atlas/internal/vfs"
	"github.com/Deniz-1114/atlas/internal/youtube"
)

//go:embed assets/logo.png
var atlasLogoPNG []byte

//go:embed assets/favicon.ico
var atlasFaviconICO []byte

// Handler serves the Atlas Web UI and its JSON APIs.
type Handler struct {
	cfg      *config.Config
	cache    *vfs.MemoryCache
	resolver *stream.MultiResolver
	liveMgr  *live.Manager
	proxy    *stream.ProxyHandler
	dbInst   *auth.Database
	libInst  *config.LibraryManager
	ytMu     sync.Mutex
	ytStore  *youtube.Store
	ytErr    error
}

// NewHandler creates a new Web UI Handler.
func NewHandler(cfg *config.Config, cache *vfs.MemoryCache, resolver *stream.MultiResolver) *Handler {
	return &Handler{
		cfg:      cfg,
		cache:    cache,
		resolver: resolver,
		proxy:    stream.NewProxyHandler(cfg, cache),
	}
}

// SetDB sets an optional auth.Database for dependency injection. If not set,
// auth.DB() singleton is used.
func (h *Handler) SetDB(db *auth.Database) {
	h.dbInst = db
}

// SetLibrary sets an optional config.LibraryManager for dependency injection.
// If not set, config.Library() singleton is used.
func (h *Handler) SetLibrary(lib *config.LibraryManager) {
	h.libInst = lib
}

// SetLiveServices wires the Live TV manager and shared stream proxy handler into the Web UI handler.
func (h *Handler) SetLiveServices(mgr *live.Manager, proxy *stream.ProxyHandler) {
	h.liveMgr = mgr
	if proxy != nil {
		h.proxy = proxy
	}
}

// db returns the injected database or the singleton.
func (h *Handler) db() *auth.Database {
	if h.dbInst != nil {
		return h.dbInst
	}
	return auth.DB()
}

// lib returns the injected library manager or the singleton.
func (h *Handler) lib() *config.LibraryManager {
	if h.libInst != nil {
		return h.libInst
	}
	return config.Library()
}

func (h *Handler) getLiveManager() *live.Manager {
	if h.liveMgr == nil {
		h.liveMgr = live.NewManager()
	}
	return h.liveMgr
}

// ServeHTTP handles root "/" requests, static embedded assets or routes to APIs.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(material3HTML))
		return
	}
	if r.URL.Path == "/logo.png" || r.URL.Path == "/assets/logo.png" {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(atlasLogoPNG)
		return
	}
	if r.URL.Path == "/favicon.ico" || r.URL.Path == "/assets/favicon.ico" {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(atlasFaviconICO)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		h.HandleAPI(w, r)
		return
	}
	http.NotFound(w, r)
}

// HandleAPI dispatches JSON API routes to domain handlers.
func (h *Handler) HandleAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS, DELETE")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Atlas-Token, X-File-Name")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api")
	switch {
	case strings.HasPrefix(path, "/youtube/"):
		h.handleYouTubeAPI(w, r, path)
	case path == "/auth/register" && r.Method == http.MethodPost:
		h.handleAuthRegister(w, r)
	case path == "/auth/login" && r.Method == http.MethodPost:
		h.handleAuthLogin(w, r)
	case path == "/auth/logout" && r.Method == http.MethodPost:
		h.handleAuthLogout(w, r)
	case path == "/auth/me" && r.Method == http.MethodGet:
		h.handleAuthMe(w, r)
	case path == "/auth/me" && r.Method == http.MethodPut:
		h.handleProfileUpdate(w, r)
	case path == "/search":
		h.handleSearch(w, r)
	case path == "/sources":
		h.handleDiscoverSources(w, r)
	case path == "/library" && r.Method == http.MethodGet:
		h.handleLibraryList(w, r)
	case path == "/library/add" && r.Method == http.MethodPost:
		h.handleLibraryAdd(w, r)
	case (path == "/library/remove" && r.Method == http.MethodPost) || (path == "/library" && r.Method == http.MethodDelete):
		h.handleLibraryRemove(w, r)
	case path == "/library/provider" && r.Method == http.MethodPost:
		h.handleLibraryProvider(w, r)
	case path == "/providers":
		h.handleProviders(w, r)
	case path == "/providers/health" && r.Method == http.MethodGet:
		h.handleProvidersHealth(w, r)
	case path == "/library/export" && r.Method == http.MethodGet:
		h.handleLibraryExport(w, r)
	case path == "/library/import" && r.Method == http.MethodPost:
		h.handleLibraryImport(w, r)
	case path == "/library/watch-progress" && r.Method == http.MethodGet:
		h.handleWatchProgressList(w, r)
	case path == "/library/watch-progress" && r.Method == http.MethodPost:
		h.handleWatchProgressUpsert(w, r)
	case path == "/movieofthenight/services" && r.Method == http.MethodGet:
		h.handleMovieOfTheNightServices(w, r)
	case path == "/movieofthenight/movies" && r.Method == http.MethodGet:
		h.handleMovieOfTheNightMovies(w, r)
	case path == "/settings/movieofthenight-key" && r.Method == http.MethodGet:
		h.handleMovieOfTheNightKeyStatus(w, r)
	case path == "/settings/movieofthenight-key" && r.Method == http.MethodPut:
		h.handleMovieOfTheNightKeySave(w, r)
	case path == "/settings/movieofthenight-key" && r.Method == http.MethodDelete:
		h.handleMovieOfTheNightKeyDelete(w, r)
	case path == "/music/search" || path == "/music/resolve" || strings.HasPrefix(path, "/music/stream"):
		h.HandleMusicAPI(w, r, path)
	case path == "/status":
		h.handleStatus(w, r)
	case path == "/live/channels" && r.Method == http.MethodGet:
		h.handleLiveChannels(w, r)
	case path == "/live/sources" && r.Method == http.MethodGet:
		h.handleLiveSources(w, r)
	case path == "/live/epg" && r.Method == http.MethodGet:
		h.handleLiveEPG(w, r)
	case path == "/live/extra-sources" && r.Method == http.MethodGet:
		h.handleLiveExtraSources(w, r)
	case path == "/live/extra-sources" && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleLiveExtraSourcesUpdate(w, r)
	case path == "/live/extra-sources/upload" && r.Method == http.MethodPost:
		h.handleLiveExtraSourcesUpload(w, r)
	case strings.HasPrefix(path, "/live/extra-sources/") && r.Method == http.MethodDelete:
		h.handleLiveExtraSourcesDelete(w, r, strings.TrimPrefix(path, "/live/extra-sources/"))
	case path == "/live/reload" && r.Method == http.MethodPost:
		h.handleLiveReload(w, r)
	case path == "/live/logo" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		h.handleLiveLogo(w, r)
	case path == "/live/health" && r.Method == http.MethodGet:
		h.handleLiveHealth(w, r)
	case path == "/live/health/check" && r.Method == http.MethodPost:
		h.handleLiveHealthCheck(w, r)
	case strings.HasPrefix(path, "/live/sources/") && r.Method == http.MethodGet:
		h.handleLiveChannelSources(w, r, strings.TrimPrefix(path, "/live/sources/"))
	case path == "/clients" && (r.Method == http.MethodGet || r.Method == http.MethodPost):
		h.handleClients(w, r)
	case path == "/live/prefs" && r.Method == http.MethodGet:
		h.handleLivePrefsList(w, r)
	case path == "/live/prefs/bulk" && r.Method == http.MethodPost:
		h.handleLivePrefsBulk(w, r)
	case strings.HasPrefix(path, "/live/prefs/") && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleLivePrefUpdate(w, r, strings.TrimPrefix(path, "/live/prefs/"))
	case strings.HasPrefix(path, "/live/prefs/") && r.Method == http.MethodDelete:
		h.handleLivePrefDelete(w, r, strings.TrimPrefix(path, "/live/prefs/"))
	case path == "/live/epg/status" && r.Method == http.MethodGet:
		h.handleLiveEPGStatus(w, r)
	case path == "/live/epg/refresh" && r.Method == http.MethodPost:
		h.handleLiveEPGRefresh(w, r)
	case path == "/live/scheduler" && r.Method == http.MethodGet:
		h.handleLiveSchedulerStatus(w, r)
	case path == "/backup" && r.Method == http.MethodGet:
		h.handleBackupExport(w, r)
	case path == "/backup/restore" && r.Method == http.MethodPost:
		h.handleBackupRestore(w, r)
	case path == "/ui-prefs" && r.Method == http.MethodGet:
		h.handleUIPrefsGet(w, r)
	case path == "/ui-prefs" && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleUIPrefsUpdate(w, r)
	case path == "/media" && r.Method == http.MethodGet:
		h.handleMediaList(w, r)
	case path == "/media/upload" && r.Method == http.MethodPost:
		h.handleMediaUpload(w, r)
	case strings.HasPrefix(path, "/media/") && r.Method == http.MethodDelete:
		h.handleMediaDelete(w, r, strings.TrimPrefix(path, "/media/"))
	case path == "/radio" && r.Method == http.MethodGet:
		h.handleRadioDirectoryList(w, r)
	case path == "/radio" && r.Method == http.MethodPost:
		h.handleRadioAdd(w, r)
	case path == "/radio/browse" && r.Method == http.MethodGet:
		h.handleRadioBrowse(w, r)
	case path == "/radio/catalog/refresh" && r.Method == http.MethodPost:
		h.handleRadioCatalogRefresh(w, r)
	case path == "/radio/country" && (r.Method == http.MethodGet || r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleRadioCountry(w, r)
	case strings.HasPrefix(path, "/radio/import/") && r.Method == http.MethodPost:
		h.handleRadioImport(w, r, strings.TrimPrefix(path, "/radio/import/"))
	case strings.HasPrefix(path, "/radio/click/") && r.Method == http.MethodPost:
		h.handleRadioClick(w, r, strings.TrimPrefix(path, "/radio/click/"))
	case strings.HasPrefix(path, "/radio/") && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleRadioUpdate(w, r, strings.TrimPrefix(path, "/radio/"))
	case strings.HasPrefix(path, "/radio/") && r.Method == http.MethodDelete:
		h.handleRadioDelete(w, r, strings.TrimPrefix(path, "/radio/"))
	case path == "/tmdb/home" && r.Method == http.MethodGet:
		h.handleTMDBHome(w, r)
	case path == "/tmdb/details" && r.Method == http.MethodGet:
		h.handleTMDBDetails(w, r)
	case path == "/tmdb/season" && r.Method == http.MethodGet:
		h.handleTMDBSeason(w, r)
	case path == "/tmdb/discover" && r.Method == http.MethodGet:
		h.handleTMDBDiscover(w, r)
	case path == "/tmdb/person" && r.Method == http.MethodGet:
		h.handleTMDBPerson(w, r)
	default:
		http.Error(w, `{"error":"endpoint not found"}`, http.StatusNotFound)
	}
}

// clientBaseURL returns the best client-reachable base URL for the current request.
func (h *Handler) clientBaseURL(r *http.Request) string {
	useTLS := (r != nil && r.TLS != nil) ||
		(h.cfg != nil && h.cfg.TLSEnabled) ||
		(r != nil && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	baseURL := h.cfg.BaseURL
	reqHost := ""
	if r != nil {
		reqHost = strings.TrimSpace(r.Host)
	}
	if reqHost != "" {
		lowHost := strings.ToLower(reqHost)
		if strings.HasPrefix(lowHost, "127.0.0.1") || strings.HasPrefix(lowHost, "localhost") || strings.HasPrefix(lowHost, "[::1]") {
			lan := config.DetectLANAddressesWithScheme(h.cfg.Port, useTLS)
			if lan.PrimaryIP != "" && lan.PrimaryIP != "127.0.0.1" && (h.cfg.Host == "" || h.cfg.Host == "0.0.0.0" || h.cfg.Host == "::") {
				return lan.PrimaryURL
			}
			return scheme + "://" + reqHost
		}
		return scheme + "://" + reqHost
	}
	return baseURL
}

// embed asset placeholders are populated by the go:embed directives below.
