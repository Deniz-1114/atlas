package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Deniz-1114/atlas/internal/auth"
	"github.com/Deniz-1114/atlas/internal/config"
	"github.com/Deniz-1114/atlas/internal/live"
	"github.com/Deniz-1114/atlas/internal/providers"
)

// HandleLiveM3U dynamically generates an IPTV M3U8 playlist (/live.m3u & /live.m3u8)
// backed by Atlas's Live TV catalog, Kool.ws pools, and Sports platform resolvers.
func (h *Handler) HandleLiveM3U(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="atlas-canli-tv.m3u"`)
	} else {
		w.Header().Set("Content-Disposition", `inline; filename="atlas-canli-tv.m3u"`)
	}

	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			w.Header().Set("WWW-Authenticate", `Basic realm="Atlas Live TV"`)
			http.Error(w, "#EXTM3U\n#EXTINF:-1,Yetkisiz Erisim - Lutfen kullanici adi ve sifrenizi girin\n", http.StatusUnauthorized)
			return
		}
	}

	baseURL := h.clientBaseURL(r)
	q := r.URL.Query()
	filterGroup := strings.ToLower(strings.TrimSpace(q.Get("group")))
	filterQuery := strings.ToLower(strings.TrimSpace(q.Get("q")))
	preferredSource := strings.TrimSpace(q.Get("source"))
	includeAllSources := func() bool {
		v := strings.ToLower(strings.TrimSpace(q.Get("sources")))
		return v == "all" || v == "1" || v == "true"
	}()

	channels := live.GetVisibleChannels(r.Context())
	var sb strings.Builder
	sb.WriteString("#EXTM3U\n")

	for _, ch := range channels {
		groupLabel := ch.CleanGroup
		if ch.Favorite && ch.CustomGroup == "" {
			groupLabel = live.FavoriteGroupLabel
		}
		if filterGroup != "" && !strings.Contains(strings.ToLower(ch.Group+" "+ch.CleanGroup+" "+groupLabel), filterGroup) {
			continue
		}
		if filterQuery != "" && !strings.Contains(strings.ToLower(ch.Name+" "+ch.ID), filterQuery) {
			continue
		}
		cleanTitle := strings.ReplaceAll(ch.Name, ",", " ")
		// BG channels recover their logo from an embedded table of external URLs
		// (i.imgur.com, wikimedia, …). Players fetch tvg-logo directly, so point
		// them at our own origin instead of hot-linking third-party hosts.
		logoURL := strings.TrimSpace(ch.Logo)
		if strings.HasPrefix(logoURL, "http://") || strings.HasPrefix(logoURL, "https://") {
			logoURL = fmt.Sprintf("%s/live/logo?id=%s", baseURL, url.QueryEscape(ch.ID))
		}
		streamURL := fmt.Sprintf("%s/live/stream?id=%s", baseURL, url.QueryEscape(ch.ID))
		if preferredSource != "" {
			streamURL += "&source=" + url.QueryEscape(preferredSource)
		}

		if !includeAllSources {
			sb.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%s\" tvg-name=\"%s\" tvg-logo=\"%s\" group-title=\"%s\",%s\n%s\n",
				strings.TrimPrefix(ch.ID, "tv:"), cleanTitle, logoURL, groupLabel, cleanTitle, streamURL))
			continue
		}

		// One entry per source. The first one is the plain entry (the resolver's
		// own pick, or the pin); mirrors carry the source name in the title so a
		// player that shows duplicates still lets a person tell them apart.
		sb.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%s\" tvg-name=\"%s\" tvg-logo=\"%s\" group-title=\"%s\",%s\n%s\n",
			strings.TrimPrefix(ch.ID, "tv:"), cleanTitle, logoURL, groupLabel, cleanTitle, streamURL))
		for idx, mirror := range live.ChannelSourceChoices(ch) {
			if strings.TrimSpace(mirror.URL) == "" || mirror.URL == strings.TrimSpace(ch.PreferredSource) {
				continue
			}
			label := strings.ReplaceAll(cleanTitle+" · "+mirror.Label, ",", " ")
			mirrorURL := fmt.Sprintf("%s/live/stream?id=%s&src=%s", baseURL, url.QueryEscape(ch.ID), strconv.Itoa(idx))
			sb.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%s_%d\" tvg-name=\"%s\" tvg-logo=\"%s\" group-title=\"%s\",%s\n%s\n",
				strings.TrimPrefix(ch.ID, "tv:"), idx+1, label, logoURL, groupLabel, label, mirrorURL))
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(sb.String()))
}

// HandleLiveStream resolves and proxies a Live TV channel stream (/live/stream?id=...&source=...).
func (h *Handler) HandleLiveStream(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "*")
		w.WriteHeader(http.StatusOK)
		return
	}

	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("id"))
	if id == "" {
		id = strings.TrimSpace(q.Get("channel"))
	}
	if id == "" {
		http.Error(w, "missing id parameter", http.StatusBadRequest)
		return
	}
	source := strings.TrimSpace(q.Get("source"))
	// ?src=<n> addresses one of the channel's sources by index, which is how the
	// playlist's "all sources" entries point at their mirror (the URL itself is
	// never exposed in the playlist).
	if rawIdx := strings.TrimSpace(q.Get("src")); rawIdx != "" {
		if idx, convErr := strconv.Atoi(rawIdx); convErr == nil {
			if ch := live.FindChannel(r.Context(), id); ch != nil {
				if choices := live.ChannelSourceChoices(*ch); idx >= 0 && idx < len(choices) && choices[idx].URL != "" {
					source = choices[idx].URL
				}
			}
		}
	}

	var res *providers.StreamResult
	var err error
	if q.Get("force_source") == "1" && source != "" {
		res, err = h.getLiveManager().ResolveChannelWithSourceOverride(r.Context(), id, source)
	} else {
		res, err = h.getLiveManager().ResolveChannel(r.Context(), id, source)
	}
	if err != nil || res == nil || res.Primary.URL == "" {
		msg := "no live stream sources resolved"
		if err != nil {
			msg = err.Error()
		}
		http.Error(w, msg, http.StatusBadGateway)
		return
	}

	if err := h.proxy.ServeLiveStreamResult(w, r, res); err != nil {
		// A scraped channel's signed URL can die before the server thinks it
		// has: re-resolve it once and retry before reporting the failure. The
		// headers are only written when a candidate actually fails, so nothing
		// has reached the client yet.
		if fresh, ok := live.RefreshScrapedChannelStream(r.Context(), res.Primary.URL); ok && fresh != nil && fresh.URL != "" {
			retry := &providers.StreamResult{Primary: *fresh, Alternates: res.Alternates}
			if retryErr := h.proxy.ServeLiveStreamResult(w, r, retry); retryErr == nil {
				return
			} else {
				err = retryErr
			}
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
	}
}

func appendPlaylistAuthToken(rawURL, token string) string {
	if strings.TrimSpace(token) == "" {
		return rawURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	query := parsed.Query()
	query.Set("token", token)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// HandlePlaylistM3U dynamically generates an M3U8 playlist (/playlist.m3u & /playlist.m3u8)
// for VLC (Android, iOS, Desktop), IINA, PotPlayer, and IPTV players that lack a WebDAV browser.
func (h *Handler) HandlePlaylistM3U(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="atlas-kutuphane.m3u"`)
	} else {
		w.Header().Set("Content-Disposition", `inline; filename="atlas-kutuphane.m3u"`)
	}

	// Determine a client-reachable base URL while preserving HTTPS behind TLS or a reverse proxy.
	baseURL := h.cfg.BaseURL
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwardedProto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); strings.EqualFold(forwardedProto, "https") {
		scheme = "https"
	}
	reqHost := strings.TrimSpace(r.Host)
	if reqHost != "" {
		lowHost := strings.ToLower(reqHost)
		if strings.HasPrefix(lowHost, "127.0.0.1") || strings.HasPrefix(lowHost, "localhost") || strings.HasPrefix(lowHost, "[::1]") {
			lan := config.DetectLANAddresses(h.cfg.Port)
			if lan.PrimaryIP != "" && lan.PrimaryIP != "127.0.0.1" && (h.cfg.Host == "" || h.cfg.Host == "0.0.0.0" || h.cfg.Host == "::") {
				baseURL = lan.PrimaryURL
				if scheme == "https" {
					baseURL = strings.Replace(baseURL, "http://", "https://", 1)
				}
			} else {
				baseURL = scheme + "://" + reqHost
			}
		} else {
			baseURL = scheme + "://" + reqHost
		}
	}

	q := r.URL.Query()
	playlistToken := strings.TrimSpace(q.Get("token"))
	filterID := strings.TrimSpace(q.Get("id"))
	filterType := strings.ToLower(strings.TrimSpace(q.Get("type")))
	filterSeason, _ := strconv.Atoi(strings.TrimSpace(q.Get("season")))
	filterEpisode, _ := strconv.Atoi(strings.TrimSpace(q.Get("episode")))
	overrideProv := strings.TrimSpace(q.Get("provider"))
	overrideAudio := strings.TrimSpace(q.Get("audio"))
	if overrideAudio == "" {
		overrideAudio = "auto"
	}
	overrideQuality := strings.TrimSpace(q.Get("quality"))
	if overrideQuality == "" {
		overrideQuality = "auto"
	}

	var items []config.LibraryItem
	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			w.Header().Set("WWW-Authenticate", `Basic realm="Atlas Playlist"`)
			http.Error(w, "#EXTM3U\n#EXTINF:-1,Yetkisiz Erisim - Lutfen kullanici adi ve sifrenizi girin\n", http.StatusUnauthorized)
			return
		}
		var err error
		items, err = auth.DB().GetUserLibrary(u.ID)
		if err != nil {
			items = []config.LibraryItem{}
		}
	} else {
		items = config.Library().All()
	}

	var sb strings.Builder
	sb.WriteString("#EXTM3U\n")

	for _, it := range items {
		if filterID != "" && it.ID != filterID {
			continue
		}
		if filterType != "" && !strings.EqualFold(it.Type, filterType) {
			continue
		}

		prov := it.SelectedProvider
		if overrideProv != "" {
			prov = overrideProv
		}
		if prov == "" {
			prov = "auto"
		}

		displayTitle := it.Title
		if it.Year != "" {
			displayTitle = fmt.Sprintf("%s (%s)", it.Title, it.Year)
		}
		cleanTitle := strings.ReplaceAll(displayTitle, ",", " ")
		logo := it.PosterURL

		if it.Type == "movie" {
			subURL := fmt.Sprintf("%s/sub/resolve?type=movie&tmdb_id=%d&title=%s&original_title=%s&year=%s&lang=tr&format=vtt",
				baseURL, it.TMDBID, url.QueryEscape(it.Title), url.QueryEscape(it.OriginalTitle), url.QueryEscape(it.Year))
			streamURL := fmt.Sprintf("%s/stream/resolve?type=movie&tmdb_id=%d&title=%s&original_title=%s&year=%s&provider=%s&audio=%s&quality=%s",
				baseURL, it.TMDBID, url.QueryEscape(it.Title), url.QueryEscape(it.OriginalTitle), url.QueryEscape(it.Year), url.QueryEscape(prov), url.QueryEscape(overrideAudio), url.QueryEscape(overrideQuality))
			subURL = appendPlaylistAuthToken(subURL, playlistToken)
			streamURL = appendPlaylistAuthToken(streamURL, playlistToken)
			sb.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%d\" tvg-logo=\"%s\" group-title=\"Filmler\",%s\n#EXTVLCOPT:sub-file=%s\n%s\n",
				it.TMDBID, logo, cleanTitle, subURL, streamURL))
			continue
		}

		// Series or Anime
		itemCopy := it
		seasons := itemCopy.Seasons
		if len(seasons) == 0 {
			providers.PrewarmLibraryItemMetadata(r.Context(), &itemCopy)
			seasons = itemCopy.Seasons
		}
		if len(seasons) == 0 {
			seasons = []config.LibrarySeason{{SeasonNumber: 1, EpisodeCount: 12}}
		}

		catGroup := "Diziler"
		if it.Type == "anime" {
			catGroup = "Animeler"
		}
		groupTitle := fmt.Sprintf("%s - %s", catGroup, cleanTitle)

		for _, s := range seasons {
			if s.SeasonNumber <= 0 {
				continue
			}
			if filterSeason > 0 && s.SeasonNumber != filterSeason {
				continue
			}
			epCount := s.EpisodeCount
			if epCount <= 0 {
				epCount = 12
			}
			for ep := 1; ep <= epCount; ep++ {
				if filterEpisode > 0 && ep != filterEpisode {
					continue
				}
				epLabel := fmt.Sprintf("%s - S%02dE%02d", cleanTitle, s.SeasonNumber, ep)
				subURL := fmt.Sprintf("%s/sub/resolve?type=%s&tmdb_id=%d&title=%s&original_title=%s&year=%s&season=%d&episode=%d&lang=tr&format=vtt",
					baseURL, it.Type, it.TMDBID, url.QueryEscape(it.Title), url.QueryEscape(it.OriginalTitle), url.QueryEscape(it.Year), s.SeasonNumber, ep)
				streamURL := fmt.Sprintf("%s/stream/resolve?type=%s&tmdb_id=%d&title=%s&original_title=%s&year=%s&season=%d&episode=%d&provider=%s&audio=%s&quality=%s",
					baseURL, it.Type, it.TMDBID, url.QueryEscape(it.Title), url.QueryEscape(it.OriginalTitle), url.QueryEscape(it.Year), s.SeasonNumber, ep, url.QueryEscape(prov), url.QueryEscape(overrideAudio), url.QueryEscape(overrideQuality))
				subURL = appendPlaylistAuthToken(subURL, playlistToken)
				streamURL = appendPlaylistAuthToken(streamURL, playlistToken)
				sb.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%d_S%02dE%02d\" tvg-logo=\"%s\" group-title=\"%s\",%s\n#EXTVLCOPT:sub-file=%s\n%s\n",
					it.TMDBID, s.SeasonNumber, ep, logo, groupTitle, epLabel, subURL, streamURL))
			}
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(sb.String()))
}
