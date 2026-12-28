package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Deniz-1114/atlas/internal/providers"
)

func (h *Handler) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		_ = json.NewEncoder(w).Encode([]providers.TMDBSearchResult{})
		return
	}

	results, err := providers.SearchTMDBUnified(r.Context(), query)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(results)
}

func (h *Handler) handleDiscoverSources(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	mediaType := strings.ToLower(strings.TrimSpace(q.Get("type")))
	tmdbID, _ := strconv.Atoi(q.Get("tmdb_id"))
	title := strings.TrimSpace(q.Get("title"))
	origTitle := strings.TrimSpace(q.Get("original_title"))
	year := strings.TrimSpace(q.Get("year"))
	season, _ := strconv.Atoi(strings.TrimSpace(q.Get("season")))
	episode, _ := strconv.Atoi(strings.TrimSpace(q.Get("episode")))

	if season <= 0 {
		season = 1
	}
	if episode <= 0 {
		episode = 1
	}

	sources := h.resolver.DiscoverSources(r.Context(), mediaType, tmdbID, title, origTitle, year, season, episode)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"sources": sources,
	})
}

func (h *Handler) handleProviders(w http.ResponseWriter, r *http.Request) {
	all := providers.All()
	type ProvInfo struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Title    string `json:"title"`
		Category string `json:"category"`
		Icon     string `json:"icon"`
		Domain   string `json:"domain"`
	}
	var list []ProvInfo
	for _, p := range all {
		id := strings.ToLower(p.ID())
		cat := "Genel"
		cleanTitle := p.Name()
		icon := "bolt"
		domain := ""

		switch id {
		// Anime
		case "animecix":
			cat, cleanTitle, icon, domain = "Anime", "AnimeciX", "anime", "animecix.tv"
		case "anizium":
			cat, cleanTitle, icon, domain = "Anime", "Anizium", "anime", "anizium.co"
		case "sonanime":
			cat, cleanTitle, icon, domain = "Anime", "SonAnime", "anime", "sonanime.com"
		case "animom":
			cat, cleanTitle, icon, domain = "Anime", "AniMom", "anime", "animom.org"
		case "seicode":
			cat, cleanTitle, icon, domain = "Anime", "SeiCode", "anime", "seicode.net"
		case "asyaanimeleri":
			cat, cleanTitle, icon, domain = "Anime", "AsyaAnimeleri", "anime", "asyaanimeleri.top"

		// Diziler
		case "diziboxizle":
			cat, cleanTitle, icon, domain = "Dizi", "DiziBox", "tv", "diziboxizle.com"
		case "diziyou":
			cat, cleanTitle, icon, domain = "Dizi", "DiziYou", "tv", "diziyou.one"
		case "dizimom":
			cat, cleanTitle, icon, domain = "Dizi", "DiziMom", "tv", "dizimom.diy"
		case "dizipod":
			cat, cleanTitle, icon, domain = "Dizi", "DiziPod", "tv", "dizipod.com"
		case "dizibak":
			cat, cleanTitle, icon, domain = "Dizi", "DiziBak", "tv", "dizibak.net"
		case "yabancidizi":
			cat, cleanTitle, icon, domain = "Dizi", "Yabancı Dizi", "tv", "yabancidizi.news"
		case "puhutv":
			cat, cleanTitle, icon, domain = "Dizi", "PuhuTV", "tv", "puhutv.com"
		case "trdiziizle":
			cat, cleanTitle, icon, domain = "Dizi", "TrDiziİzle", "tv", "trdiziizle.tv"
		case "tvdiziler":
			cat, cleanTitle, icon, domain = "Dizi", "TvDiziler", "tv", "tvdiziler.tv"
		case "atlas_diziler":
			cat, cleanTitle, icon, domain = "Dizi", "Atlas Dizi Arşivi", "folder", "github.com/falsisdev/anthology"

		// Filmler
		case "hdfilmcehennemi":
			cat, cleanTitle, icon, domain = "Film", "HDFilmCehennemi (.is)", "film", "hdfilmcehennemi.is"
		case "hdfilmcehennemi_stremio":
			cat, cleanTitle, icon, domain = "Film", "HDFilmCehennemi Stremio (.nl)", "film", "hdfilmcehennemi.nl"
		case "filmmodu":
			cat, cleanTitle, icon, domain = "Film", "FilmModu", "film", "filmmodu.one"
		case "hdfilmizle":
			cat, cleanTitle, icon, domain = "Film", "HDFilmİzle", "film", "hdfilmizle.vip"
		case "hdfilmdelisi":
			cat, cleanTitle, icon, domain = "Film", "HDFilmDelisi", "film", "hdfilmdelisi.one"
		case "kultfilmler":
			cat, cleanTitle, icon, domain = "Film", "Kült Filmler", "film", "kultfilmler.net"
		case "liderfilmizle":
			cat, cleanTitle, icon, domain = "Film", "LiderFilmİzle", "film", "liderfilmizle.vip"
		case "setfilmizle":
			cat, cleanTitle, icon, domain = "Film", "SetFilmİzle", "film", "setfilmizle.ltd"
		case "vidlink":
			cat, cleanTitle, icon, domain = "Film", "VidLink Cloud", "cloud", "vidlink.pro"
		case "vidmody":
			cat, cleanTitle, icon, domain = "Film", "Vidmody", "film", "vidmody.com"
		case "webteizle":
			cat, cleanTitle, icon, domain = "Film", "Webteİzle", "film", "webteizle.info"
		case "youtube_dizifilm":
			cat, cleanTitle, icon, domain = "Film", "YouTube Dizi & Film", "play", "youtube.com"
		case "atlas_m3u":
			cat, cleanTitle, icon, domain = "Film", "Atlas M3U Arşivi", "folder", "github.com/falsisdev/anthology"
		default:
			cat, cleanTitle, icon, domain = "Diğer", p.Name(), "bolt", ""
		}

		list = append(list, ProvInfo{
			ID:       p.ID(),
			Name:     p.Name(),
			Title:    cleanTitle,
			Category: cat,
			Icon:     icon,
			Domain:   domain,
		})
	}
	_ = json.NewEncoder(w).Encode(list)
}
