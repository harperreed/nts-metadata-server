// ABOUTME: Main server file for NTS metadata caching proxy
// ABOUTME: Provides cached access to NTS Radio's live channel and mixtape APIs
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/harperreed/nts-metadata-server/cache"
	"github.com/harperreed/nts-metadata-server/handlers"
	"github.com/harperreed/nts-metadata-server/nts"
)

func main() {
	// Configuration
	ntsBaseURL := getEnv("NTS_BASE_URL", "https://www.nts.live/api/v2")
	liveCacheTTL := parseDuration(getEnv("LIVE_CACHE_TTL", "5s"))
	mixtapeCacheTTL := parseDuration(getEnv("MIXTAPE_CACHE_TTL", "30s"))
	httpTimeout := parseDuration(getEnv("HTTP_TIMEOUT", "10s"))
	maxResponseSize := int64(5 * 1024 * 1024) // 5MB
	serverPort := getEnv("SERVER_PORT", ":8080")

	// Initialize components
	sharedCache := cache.NewCache()
	ntsClient := nts.NewClient(ntsBaseURL, httpTimeout, maxResponseSize)

	// Create handlers
	liveHandler := handlers.NewLiveHandler(sharedCache, ntsClient, liveCacheTTL)
	mixtapeHandler := handlers.NewMixtapeHandler(sharedCache, ntsClient, mixtapeCacheTTL)
	nowPlayingHandler := handlers.NewNowPlayingHandler(sharedCache, ntsClient, liveCacheTTL)

	// Setup router
	router := mux.NewRouter()
	router.Handle("/api/live/{channel}", liveHandler).Methods("GET")
	router.Handle("/api/live/{channel}/now-playing", nowPlayingHandler).Methods("GET")
	router.Handle("/api/mixtapes/{alias}", mixtapeHandler).Methods("GET")
	router.PathPrefix("/").Handler(http.FileServer(http.Dir("./static/")))

	// Create server
	srv := &http.Server{
		Addr:         serverPort,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("Server starting on %s\n", serverPort)
		log.Printf("Live cache TTL: %v, Mixtape cache TTL: %v\n", liveCacheTTL, mixtapeCacheTTL)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	// Graceful shutdown
	log.Println("Shutting down server...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server forced to shutdown: %v", err)
	}

	log.Println("Server stopped")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func parseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		log.Printf("Invalid duration '%s', using default", s)
		return 5 * time.Second
	}
	return d
}
