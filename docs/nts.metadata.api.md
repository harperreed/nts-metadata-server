# **NTS Metadata API Reference (v2)**

This document describes the structure of the JSON responses from the unauthenticated NTS API endpoints, inferred from a client application's data models.

## **Base URL**

All endpoints share the following base path:

https://www.nts.live/api/v2/

## **1\. Live Broadcasts (/live)**

Retrieves information about the currently playing and upcoming shows across all live channels (typically Channel 1 and Channel 2).

Endpoint: GET /live  
Response Type (Swift Model): LiveBroadcastsResponse

### **LiveBroadcastsResponse Structure**

| Field Name | Type | Description |
| :---- | :---- | :---- |
| results | Array of Channel | The list of active live channels and their current/next broadcasts. |
| links | Array of Link | Hypermedia links related to the response (e.g., self-link). |

### **Channel Structure**

Represents a single live streaming channel.

| Field Name | Type | Description |
| :---- | :---- | :---- |
| channel\_name | String | The identifier for the channel (e.g., "1", "2"). |
| now | Broadcast | The show currently playing on this channel. |
| next | Broadcast | The immediate next show scheduled after the current one. |
| next2 \- nextN | Broadcast | Subsequent upcoming shows (may have fewer details/embeds than now or next). |

### **Broadcast Structure**

Represents a scheduled program or show.

| Field Name | Type | Description |
| :---- | :---- | :---- |
| broadcast\_title | String | The user-facing title of the broadcast. |
| start\_timestamp | String (ISO 8601\) | UTC timestamp for when the broadcast starts. |
| end\_timestamp | String (ISO 8601\) | UTC timestamp for when the broadcast ends. |
| links | Array of Link | API links related to this specific broadcast. |
| embeds | Map/Dictionary | Contains nested data structures, most notably the details embed. |

### **Broadcast details Embed (Within broadcast.embeds)**

Provides rich metadata about the show/episode.

| Field Name | Type | Description |
| :---- | :---- | :---- |
| status | String | Status of the media ("published", "pending", etc.). |
| updated | String (ISO 8601\) | Date this embedded media was last updated. |
| name | String | Full name of the program. |
| description | String | Plain text description of the program. |
| description\_html | String | HTML-formatted description of the program. |
| external\_links | Array of URLs | Social media or external links related to the show. |
| location\_short | String (Optional) | Shortened location (e.g., "LDN", "NYC"). |
| location\_long | String (Optional) | Full location (e.g., "London", "New York"). |
| media | Media | Image URLs for the broadcast artwork. |
| episode\_alias | String (Optional) | Slug for the specific episode. |
| show\_alias | String | Slug for the overarching show. |
| broadcast | String (ISO 8601\) | Date of the original broadcast. |
| mixcloud | URL (Optional) | Link to the Mixcloud recording (if available). |

## **2\. Infinite Mixtapes (/mixtapes)**

Retrieves metadata for NTS's pre-curated, endlessly streaming thematic mixes.

**Endpoint:** GET /mixtapes **Response Type (Swift Model):** MixtapesResponse

### **MixtapesResponse Structure**

| Field Name | Type | Description |
| :---- | :---- | :---- |
| metadata | Map/Dictionary | Contains general information about the mixtapes collection (e.g., subtitle, credits, video link). |
| results | Array of Mixtape | The list of available infinite mixtapes. |
| links | Array of Link | Hypermedia links related to the response (e.g., self-link). |

### **Mixtape Structure**

Represents a single continuous audio stream.

| Field Name | Type | Description |
| :---- | :---- | :---- |
| mixtape\_alias | String | The URL slug/identifier for the mixtape (e.g., "poolside"). |
| title | String | The name of the mixtape (e.g., "Poolside"). |
| subtitle | String | A short tagline for the mixtape. |
| description | String | Plain text description of the mixtape's genre/mood. |
| description\_html | String | HTML-formatted description. |
| audio\_stream\_endpoint | URL | The direct streaming URL (.m3u8 or similar) for the audio. **Crucial for playback.** |
| media | Media | Image URLs for the mixtape artwork. |
| now\_playing\_topic | String | Field of unknown/placeholder usage ("" in samples). |
| credits | Array of Maps | Array detailing contributors/shows used in the mixtape (name and path). |
| links | Array of Link | API links related to this specific mixtape. |

## **3\. Common Data Structures**

### **Media Structure**

Provides various resolutions and types of artwork URLs.

| Field Name | Type | Description |
| :---- | :---- | :---- |
| background\_large | URL (Optional) | Large background image URL (usually a portrait orientation/high resolution). |
| background\_medium\_large | URL (Optional) | Medium-large background image URL. |
| picture\_large | URL | Large square image URL (primary artwork). |
| picture\_medium\_large | URL | Medium-large square image URL. |
| picture\_medium | URL | Medium square image URL. |
| picture\_small | URL | Small square image URL. |
| picture\_thumb | URL | Thumbnail square image URL. |

### **Link Structure**

Used in response objects for navigation and self-reference (Hypermedia design).

| Field Name | Type | Description |
| :---- | :---- | :---- |
| href | String (URL) | The URL for the linked resource. |
| rel | String | The relationship type (e.g., "self", "details", "tracklist", "show"). |
| type | String | The expected MIME type of the linked resource (e.g., "application/vnd.episode+json;charset=utf-8"). |

