package main

import (
	"flag"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/Deniz-1114/atlas/internal/config"
	"github.com/Deniz-1114/atlas/internal/logger"
	"github.com/Deniz-1114/atlas/internal/server"
)

func main() {
	cfg := config.Get()
	if err := config.Validate(); err != nil {
		logger.Get().Fatalf("[FATAL] Invalid configuration: %v", err)
	}
	hostFlag := flag.String("host", config.DefaultHost, "Bind host address")
	defaultPort := config.DefaultPort
	if envPort := os.Getenv("PORT"); envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p > 0 {
			defaultPort = p
		}
	}
	portFlag := flag.Int("port", defaultPort, "Bind port number")
	watchlistFlag := flag.String("watchlist", "", "Path to watchlist.json file")
	libraryFlag := flag.String("library", "", "Path to library.json file")
	publicURLFlag := flag.String("public-url", os.Getenv("ATLAS_PUBLIC_URL"), "Client-facing base URL written into .strm files (e.g. http://debian:8085)")
	multiUserFlag := flag.Bool("multi-user", cfg.MultiUser, "Enable multi-user authentication mode with SQLite")
	xtreamUsername := os.Getenv("XTREAM_USERNAME")
	if xtreamUsername == "" {
		xtreamUsername = "atlas"
	}
	xtreamPassword := os.Getenv("XTREAM_PASSWORD")
	if xtreamPassword == "" {
		xtreamPassword = "atlas"
	}
	xtreamUserFlag := flag.String("xtream-username", xtreamUsername, "Xtream API username (default: atlas; also XTREAM_USERNAME)")
	xtreamPassFlag := flag.String("xtream-password", xtreamPassword, "Xtream API password (default: atlas; also XTREAM_PASSWORD)")
	dbPathFlag := flag.String("db", os.Getenv("DB_PATH"), "Path to SQLite database file")
	dataDirFlag := flag.String("data-dir", os.Getenv("ATLAS_DATA_DIR"), "Persistent directory for library, YouTube subscriptions/history, watchlist, database, and caches")
	flag.Parse()

	inst, err := server.Start(server.Options{
		Host:           *hostFlag,
		Port:           *portFlag,
		DataDir:        *dataDirFlag,
		WatchlistPath:  *watchlistFlag,
		LibraryPath:    *libraryFlag,
		PublicURL:      *publicURLFlag,
		MultiUser:      *multiUserFlag,
		DBPath:         *dbPathFlag,
		XtreamUsername: *xtreamUserFlag,
		XtreamPassword: *xtreamPassFlag,
	})
	if err != nil {
		logger.Get().Fatalf("[FATAL] Failed to start atlas: %v", err)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	logger.Get().Infof("[INFO] Shutting down atlas...")
	if err := inst.Stop(); err != nil {
		logger.Get().Infof("[WARN] Graceful shutdown error: %v", err)
	}
	logger.Get().Infof("[INFO] Server stopped cleanly.")
}
