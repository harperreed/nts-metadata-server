// ABOUTME: Tests for tracklist and current track calculation logic
// ABOUTME: Validates track timing calculations with actual and estimated offsets
package handlers

import (
	"testing"
	"time"
)

func TestCalculateCurrentTrack(t *testing.T) {
	tracks := []Track{
		{Artist: "Artist 1", Title: "Track 1", Offset: 0, Duration: 100},
		{Artist: "Artist 2", Title: "Track 2", Offset: 100, Duration: 150},
		{Artist: "Artist 3", Title: "Track 3", Offset: 250, Duration: 200},
	}

	startTime := time.Now().Add(-120 * time.Second) // 120 seconds ago

	track := calculateCurrentTrack(tracks, startTime)
	if track == nil {
		t.Fatal("Expected track, got nil")
	}
	if track.Title != "Track 2" {
		t.Errorf("Expected Track 2, got %s", track.Title)
	}
}

func TestCalculateCurrentTrackNoMatch(t *testing.T) {
	tracks := []Track{
		{Artist: "Artist 1", Title: "Track 1", Offset: 0, Duration: 100},
	}

	startTime := time.Now().Add(-200 * time.Second) // 200 seconds ago, after track ended

	track := calculateCurrentTrack(tracks, startTime)
	if track != nil {
		t.Errorf("Expected nil, got track: %s", track.Title)
	}
}

func TestCalculateCurrentTrackWithEstimates(t *testing.T) {
	tracks := []Track{
		{Artist: "Artist 1", Title: "Track 1", OffsetEstimate: 0, DurationEstimate: 100},
		{Artist: "Artist 2", Title: "Track 2", OffsetEstimate: 100, DurationEstimate: 150},
	}

	startTime := time.Now().Add(-120 * time.Second)

	track := calculateCurrentTrack(tracks, startTime)
	if track == nil {
		t.Fatal("Expected track, got nil")
	}
	if track.Title != "Track 2" {
		t.Errorf("Expected Track 2, got %s", track.Title)
	}
}

func TestCalculateCurrentTrackEmptyList(t *testing.T) {
	var tracks []Track
	startTime := time.Now()

	track := calculateCurrentTrack(tracks, startTime)
	if track != nil {
		t.Error("Expected nil for empty tracklist")
	}
}
