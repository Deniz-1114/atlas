# Atlas

A self-hosted media server that aggregates Turkish and international streaming content (movies, series, anime, live TV, local media, internet radio) and exposes it via WebDAV (.strm files), a Stremio addon, an Xtream Codes-compatible API, and a modern web UI.

## Features

- **Media Providers**: ~28 built-in providers for Turkish film/dizi/anime sites, plus cloud resolvers (VidLink, Vidmody) with TMDB-backed metadata
- **Multi-Provider Stream Resolution**: Concurrent scraping across providers with strict title/year matching, quality selection, audio preference (sub/dub/original/en_dub), and automatic failover
- **WebDAV (.strm)**: Browse your library and providers in VidHub, Infuse, Kodi, VLC, or any WebDAV client
- **Stremio Addon**: Full catalog/meta/stream/subtitles support installable in Stremio
- **Xtream Codes API**: `player_api.php`, `get.php`, `xmltv.php`, `/live/`, `/movie/`, `/series/` for IPTV players
- **Live TV & EPG**: Bulgarian live TV with signed-HLS resolution + XMLTV guide
- **Local Media & Internet Radio**: Serve local video/audio files and RadioBrowser stations
- **YouTube Library**: Sync subscriptions, history, and watch later
- **Multi-User Auth**: SQLite-backed accounts, bcrypt passwords, 30-day sessions, per-user libraries
- **Admin Dashboard**: Web UI for library, settings, providers, movie-of-the-night, and backups
- **Docker & Vercel**: Multi-stage Docker build and Vercel container deployment

## Quick Start

### Docker (recommended)

```bash
git clone https://github.com/Deniz-1114/atlas.git
cd atlas
docker compose up -d
```

Open `http://localhost:8085` for the web UI. Data persists in the `atlas-data` Docker volume.

### From Source

```bash
go build -o atlas ./cmd/atlas
ATLAS_DATA_DIR=/tmp/atlas-data PORT=8085 ./atlas
```

Then visit `http://localhost:8085/health`.

## Configuration

| Environment Variable | Default | Description |
|---|---|---|
| `PORT` | 8085 | HTTP bind port |
| `HOST` | 0.0.0.0 | Bind host |
| `ATLAS_DATA_DIR` | (cwd) | Persistent data directory (library, watchlist, DB, caches) |
| `DB_PATH` | `$ATLAS_DATA_DIR/atlas.db` | SQLite database path |
| `XTREAM_USERNAME` | atlas | Xtream Codes API username |
| `XTREAM_PASSWORD` | atlas | Xtream Codes API password |
| `AUTH_MODE` | false | Enable multi-user auth (`true` to enable) |
| `ATLAS_PUBLIC_URL` | (none) | Client-facing base URL for .strm files |
| `IP_ALLOWLIST` | (none) | Comma/CIDR-separated allowed LAN IPs |
| `ADMIN_TOKEN` | (none) | Optional admin API token for mutating routes |

## Project Structure

```
atlas/
├── cmd/atlas/          # Application entrypoint
├── internal/           # Application packages (not importable externally)
│   ├── config/         # Runtime config, watchlist, library managers
│   ├── auth/           # Multi-user auth (SQLite, bcrypt, sessions)
│   ├── providers/      # Media provider interface, registry, shared extractors
│   ├── stream/         # Multi-provider resolver + stream proxy
│   ├── vfs/            # WebDAV virtual file system (.strm generation)
│   ├── live/           # Live TV, EPG, signed-HLS resolution
│   ├── media/          # Local media + internet radio
│   ├── web/            # Web UI + admin dashboard
│   ├── server/         # HTTP server, route registration, TLS
│   └── youtube/        # YouTube library sync
├── pkg/                # Importable standalone packages
│   ├── stremio/        # Stremio addon
│   └── xtream/         # Xtream Codes-compatible API
├── deploy/             # Docker, docker-compose, Vercel, Render
├── web/ui/             # Static assets
├── scripts/            # LaunchAgent plist, Makefile helpers
├── docs/               # Architecture, deployment, provider, API guides
└── Makefile            # build / test / run / vet targets
```

## Building

```bash
make build          # host binary
make build-linux    # linux/amd64 static binary
make test           # run all tests
make vet            # go vet
make run            # build + run locally
```

## Deployment

- **Docker**: `deploy/Dockerfile` + `deploy/docker-compose.yml` (with named `atlas-data` volume)
- **Vercel**: `deploy/vercel.json` (container framework)
- **Render**: `deploy/render.yaml`

See `docs/DEPLOYMENT.md` for details.

## License

See `LICENSE`.