// ABOUTME: Tracklist and current track calculation utilities
// ABOUTME: Handles track timing logic for "now playing" feature
package handlers

import (
	"time"
)

// Track represents a single track in a tracklist
type Track struct {
	Artist           string `json:"artist"`
	Title            string `json:"title"`
	UID              string `json:"uid,omitempty"`
	Offset           int    `json:"offset,omitempty"`
	Duration         int    `json:"duration,omitempty"`
	OffsetEstimate   int    `json:"offset_estimate,omitempty"`
	DurationEstimate int    `json:"duration_estimate,omitempty"`
}

// TracklistResponse wraps the NTS API tracklist response
type TracklistResponse struct {
	Results []Track `json:"results"`
}

// calculateCurrentTrack finds the track currently playing based on elapsed time
func calculateCurrentTrack(tracks []Track, startTime time.Time) *Track {
	if len(tracks) == 0 {
		return nil
	}

	elapsed := int(time.Since(startTime).Seconds())

	for i := range tracks {
		track := &tracks[i]

		// Use actual offset/duration if available, otherwise use estimates
		offset := track.Offset
		if offset == 0 && track.OffsetEstimate > 0 {
			offset = track.OffsetEstimate
		}

		duration := track.Duration
		if duration == 0 && track.DurationEstimate > 0 {
			duration = track.DurationEstimate
		}

		// Check if current time falls within this track's window
		if elapsed >= offset && elapsed < (offset+duration) {
			return track
		}
	}

	return nil
}
