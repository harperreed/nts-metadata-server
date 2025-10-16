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

Returns metadata for the specified NTS live channel, including current "now playing" track when available.

**Parameters:**
- `channel`: "1" or "2"

**Response includes:**
- All standard NTS channel metadata
- `now_playing` field (when tracklist available): Contains current track with artist, title, offset, and duration

**Example:**
```bash
curl https://your-server.fly.dev/api/live/1
```

**Example response with now playing:**
```json
{
  "channel_name": "1",
  "now": {
    "broadcast_title": "Jazz Currents",
    "start_timestamp": "2025-10-16T14:00:00Z"
  },
  "now_playing": {
    "artist": "Hanan Townshend",
    "title": "Water Theme No. 1",
    "offset": 143,
    "duration": 212
  }
}
```

### Now Playing Track

```
GET /api/live/{channel}/now-playing
```

Returns only the currently playing track for a live channel.

**Parameters:**
- `channel`: "1" or "2"

**Response:**
- Track object when available: `{"artist": "...", "title": "...", "offset": 143, "duration": 212}`
- Or: `{"now_playing": null}` when no tracklist is available

**Example:**
```bash
curl https://your-server.fly.dev/api/live/1/now-playing
```

**Example success response:**
```json
{
  "artist": "Hanan Townshend",
  "title": "Water Theme No. 1",
  "offset": 143,
  "duration": 212
}
```

**Example unavailable response:**
```json
{
  "now_playing": null
}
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
