# NTS Metadata Server

A high-performance caching proxy for NTS Radio's metadata API. Provides fast access to live channel information and infinite mixtape data with intelligent caching.

## Features

- 🎵 Live channel metadata (Channel 1 & 2)
- 🎧 Infinite mixtape metadata
- ⚡ Smart caching (5s for live, 30s for mixtapes)
- 🔒 ETag support for client-side caching
- 🌐 CORS enabled
- 🐳 Docker ready
- ☁️ Fly.io deployment included

## API Endpoints

### Live Channels

```
GET /api/live/{channel}
```

Returns metadata for the specified NTS live channel.

**Parameters:**
- `channel`: "1" or "2"

**Example:**
```bash
curl https://your-server.fly.dev/api/live/1
```

### Mixtapes

```
GET /api/mixtapes/{alias}
```

Returns metadata for a specific infinite mixtape.

**Parameters:**
- `alias`: Mixtape identifier (e.g., "poolside", "slowfocus", "dreampop")

**Example:**
```bash
curl https://your-server.fly.dev/api/mixtapes/poolside
```

## Architecture

The server is organized into modular packages:

- `main.go` - Server setup and configuration
- `cache/` - Generic TTL-based caching layer
- `nts/` - NTS API client wrapper
- `handlers/` - HTTP request handlers

## Configuration

Set via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `NTS_BASE_URL` | `https://www.nts.live/api/v2` | NTS API base URL |
| `LIVE_CACHE_TTL` | `5s` | Cache duration for live data |
| `MIXTAPE_CACHE_TTL` | `30s` | Cache duration for mixtapes |
| `HTTP_TIMEOUT` | `10s` | Timeout for NTS API requests |
| `SERVER_PORT` | `:8080` | Server listen address |

## Development

See [CLAUDE.md](CLAUDE.md) for build commands and development workflow.

## Deployment

Automatically deploys to Fly.io on push to main branch via GitHub Actions.

## License

MIT
