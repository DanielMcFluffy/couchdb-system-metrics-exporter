// CouchDB System Metrics Exporter
//
// This application exports CouchDB _system endpoint metrics in Prometheus format.
// It runs as a sidecar container alongside CouchDB pods in Kubernetes.
package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/feedme/couchdb-system-metrics-exporter/client"
	"github.com/feedme/couchdb-system-metrics-exporter/collector"
)

// Config holds the application configuration.
type Config struct {
	CouchDBURL      string
	ListenAddr      string
	ScrapeInterval  time.Duration
	Hostname        string
	PodName         string
	Namespace       string
	ClusterName     string
	HTTPTimeout     time.Duration
	FetchMaxRetries int
	FetchRetryDelay time.Duration
	ScrapeTimeout   time.Duration
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("Starting CouchDB System Metrics Exporter")

	// Load configuration from environment
	cfg := loadConfig()
	log.Printf("Configuration: CouchDB URL=%s, Listen=%s, Hostname=%s",
		sanitizeURL(cfg.CouchDBURL), cfg.ListenAddr, cfg.Hostname)
	log.Printf("Retry config: MaxRetries=%d, RetryDelay=%s, ScrapeTimeout=%s, HTTPTimeout=%s",
		cfg.FetchMaxRetries, cfg.FetchRetryDelay, cfg.ScrapeTimeout, cfg.HTTPTimeout)

	// Create CouchDB client with retry configuration
	couchClient := client.NewClient(client.ClientConfig{
		BaseURL:       cfg.CouchDBURL,
		HTTPTimeout:   cfg.HTTPTimeout,
		MaxRetries:    cfg.FetchMaxRetries,
		RetryDelay:    cfg.FetchRetryDelay,
		ScrapeTimeout: cfg.ScrapeTimeout,
	})

	// Discover node name with retries (uses built-in retry logic now)
	if err := discoverNodeWithRetry(couchClient, cfg.Hostname, 5, 5*time.Second); err != nil {
		log.Fatalf("Failed to discover CouchDB node: %v", err)
	}

	// Create labels for metrics
	labels := collector.Labels{
		NodeName:    couchClient.GetNodeName(),
		PodName:     cfg.PodName,
		Namespace:   cfg.Namespace,
		ClusterName: cfg.ClusterName,
	}

	// Create and register the collector
	systemCollector := collector.NewSystemCollector(couchClient, labels)
	prometheus.MustRegister(systemCollector)

	// Set up HTTP server
	mux := http.NewServeMux()

	// Metrics endpoint
	mux.Handle("/metrics", promhttp.Handler())

	// Health endpoint - basic liveness check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Ready endpoint - checks if we can connect to CouchDB
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		if !couchClient.IsReady() {
			http.Error(w, "Not ready: node name not discovered", http.StatusServiceUnavailable)
			return
		}
		if err := couchClient.HealthCheck(); err != nil {
			http.Error(w, "Not ready: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Create HTTP server
	server := &http.Server{
		Addr:         cfg.ListenAddr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: cfg.ScrapeTimeout + 10*time.Second, // Allow for scrape timeout + buffer
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("HTTP server listening on %s", cfg.ListenAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server stopped")
}

// loadConfig loads configuration from environment variables.
func loadConfig() Config {
	cfg := Config{
		CouchDBURL:      getEnv("COUCHDB_URL", "http://localhost:5984"),
		ListenAddr:      getEnv("LISTEN_ADDR", ":9984"),
		Hostname:        getEnv("HOSTNAME", ""),
		PodName:         getEnv("POD_NAME", ""),
		Namespace:       getEnv("NAMESPACE", "default"),
		ClusterName:     getEnv("CLUSTER_NAME", "default"),
		HTTPTimeout:     parseDuration(getEnv("HTTP_TIMEOUT", "10s"), 10*time.Second),
		ScrapeInterval:  parseDuration(getEnv("SCRAPE_INTERVAL", "15s"), 15*time.Second),
		FetchMaxRetries: parseInt(getEnv("FETCH_MAX_RETRIES", "3"), 3),
		FetchRetryDelay: parseDuration(getEnv("FETCH_RETRY_DELAY", "500ms"), 500*time.Millisecond),
		ScrapeTimeout:   parseDuration(getEnv("SCRAPE_TIMEOUT", "30s"), 30*time.Second),
	}

	// If POD_NAME is not set, use HOSTNAME as fallback
	if cfg.PodName == "" {
		cfg.PodName = cfg.Hostname
	}

	// If HOSTNAME is still empty, use "unknown"
	if cfg.Hostname == "" {
		cfg.Hostname = "unknown"
		log.Println("WARNING: HOSTNAME environment variable not set")
	}

	if cfg.PodName == "" {
		cfg.PodName = "unknown"
	}

	return cfg
}

// getEnv gets an environment variable with a default value.
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// parseDuration parses a duration string with a default fallback.
func parseDuration(s string, defaultValue time.Duration) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		return defaultValue
	}
	return d
}

// parseInt parses an integer string with a default fallback.
func parseInt(s string, defaultValue int) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return defaultValue
	}
	return v
}

// discoverNodeWithRetry attempts to discover the CouchDB node name with retries.
// This is used at startup before the client's internal retry logic takes over.
func discoverNodeWithRetry(c *client.Client, hostname string, maxRetries int, retryInterval time.Duration) error {
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		if err := c.DiscoverNodeName(hostname); err != nil {
			lastErr = err
			log.Printf("Attempt %d/%d: Failed to discover node name: %v", i+1, maxRetries, err)
			time.Sleep(retryInterval)
			continue
		}
		return nil
	}
	return lastErr
}

// sanitizeURL removes sensitive credentials from a URL for safe logging.
// Example: http://user:pass@host:5984 -> http://user:***@host:5984
func sanitizeURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL // Return as-is if parsing fails
	}

	if parsed.User != nil {
		username := parsed.User.Username()
		if _, hasPassword := parsed.User.Password(); hasPassword {
			parsed.User = url.UserPassword(username, "***")
		}
	}

	return parsed.String()
}
