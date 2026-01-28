// Package client provides an HTTP client for interacting with CouchDB's _system endpoint.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/feedme/couchdb-system-metrics-exporter/types"
)

// Client is an HTTP client for CouchDB with retry support.
type Client struct {
	baseURL       string
	nodeName      string
	httpClient    *http.Client
	maxRetries    int
	retryDelay    time.Duration
	scrapeTimeout time.Duration
}

// ClientConfig holds configuration for creating a new Client.
type ClientConfig struct {
	BaseURL       string
	HTTPTimeout   time.Duration
	MaxRetries    int
	RetryDelay    time.Duration
	ScrapeTimeout time.Duration
}

// httpError represents an HTTP error with status code for retry decisions.
type httpError struct {
	statusCode int
	body       string
}

func (e *httpError) Error() string {
	return fmt.Sprintf("unexpected status code %d: %s", e.statusCode, e.body)
}

func (e *httpError) StatusCode() int {
	return e.statusCode
}

// NewClient creates a new CouchDB client with retry support.
func NewClient(cfg ClientConfig) *Client {
	return &Client{
		baseURL: strings.TrimSuffix(cfg.BaseURL, "/"),
		httpClient: &http.Client{
			Timeout: cfg.HTTPTimeout,
		},
		maxRetries:    cfg.MaxRetries,
		retryDelay:    cfg.RetryDelay,
		scrapeTimeout: cfg.ScrapeTimeout,
	}
}

// isRetryableError determines if an error is transient and worth retrying.
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}

	// Check for retryable HTTP status codes (502, 503, 504)
	var httpErr *httpError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode() {
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		default:
			return false
		}
	}

	// Check for context deadline exceeded (timeout)
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	// Check for network timeout
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	// Check error message for common transient failures
	errStr := strings.ToLower(err.Error())
	retryablePatterns := []string{
		"connection refused",
		"connection reset",
		"no such host",
		"i/o timeout",
		"network is unreachable",
		"temporary failure",
		"eof",
	}
	for _, pattern := range retryablePatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}

	return false
}

// doWithRetry executes an operation with retry logic and respects context timeout.
func (c *Client) doWithRetry(ctx context.Context, operationName string, operation func(ctx context.Context) error) error {
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		// Check if context is already cancelled
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return fmt.Errorf("%s: scrape timeout after %d attempts: %w", operationName, attempt, lastErr)
			}
			return fmt.Errorf("%s: scrape timeout: %w", operationName, ctx.Err())
		default:
		}

		lastErr = operation(ctx)
		if lastErr == nil {
			if attempt > 0 {
				log.Printf("%s: succeeded on attempt %d/%d", operationName, attempt+1, c.maxRetries+1)
			}
			return nil
		}

		// Check if error is retryable
		if !isRetryableError(lastErr) {
			return lastErr // Non-retryable, fail immediately
		}

		if attempt < c.maxRetries {
			delay := c.retryDelay * time.Duration(1<<attempt) // Exponential backoff: 500ms, 1s, 2s, ...
			log.Printf("%s: retryable error (attempt %d/%d), retrying in %v: %v",
				operationName, attempt+1, c.maxRetries+1, delay, lastErr)

			// Wait with context cancellation support
			select {
			case <-ctx.Done():
				return fmt.Errorf("%s: scrape timeout during retry wait: %w", operationName, lastErr)
			case <-time.After(delay):
			}
		}
	}

	return fmt.Errorf("%s: all %d attempts failed: %w", operationName, c.maxRetries+1, lastErr)
}

// DiscoverNodeName discovers the CouchDB node name by querying /_membership
// and matching the hostname against the returned nodes.
func (c *Client) DiscoverNodeName(hostname string) error {
	return c.DiscoverNodeNameWithContext(context.Background(), hostname)
}

// DiscoverNodeNameWithContext discovers the CouchDB node name with context support.
func (c *Client) DiscoverNodeNameWithContext(parentCtx context.Context, hostname string) error {
	// Create context with scrape timeout
	ctx, cancel := context.WithTimeout(parentCtx, c.scrapeTimeout)
	defer cancel()

	membership, err := c.fetchMembershipWithContext(ctx)
	if err != nil {
		return fmt.Errorf("failed to fetch membership: %w", err)
	}

	// Find the node that contains the hostname
	for _, node := range membership.AllNodes {
		if strings.Contains(node, hostname) {
			c.nodeName = node
			log.Printf("Discovered node name: %s (matched hostname: %s)", c.nodeName, hostname)
			return nil
		}
	}

	// If no match found and there's only one node, use it
	if len(membership.AllNodes) == 1 {
		c.nodeName = membership.AllNodes[0]
		log.Printf("Using single node from cluster: %s", c.nodeName)
		return nil
	}

	// Fallback to _local if no match found
	c.nodeName = "_local"
	log.Printf("No node matched hostname '%s', falling back to _local", hostname)
	return nil
}

// SetNodeName sets the node name directly (useful for testing or manual override).
func (c *Client) SetNodeName(nodeName string) {
	c.nodeName = nodeName
}

// GetNodeName returns the discovered or configured node name.
func (c *Client) GetNodeName() string {
	return c.nodeName
}

// fetchMembershipWithContext fetches the cluster membership information with retry support.
func (c *Client) fetchMembershipWithContext(ctx context.Context) (*types.Membership, error) {
	var membership *types.Membership

	err := c.doWithRetry(ctx, "fetchMembership", func(ctx context.Context) error {
		url := fmt.Sprintf("%s/_membership", c.baseURL)

		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("HTTP request failed: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			return &httpError{statusCode: resp.StatusCode, body: string(body)}
		}

		var m types.Membership
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
		membership = &m
		return nil
	})

	return membership, err
}

// FetchSystemMetrics fetches the _system metrics from CouchDB.
func (c *Client) FetchSystemMetrics() (*types.SystemMetrics, error) {
	return c.FetchSystemMetricsWithContext(context.Background())
}

// FetchSystemMetricsWithContext fetches the _system metrics from CouchDB with context support.
func (c *Client) FetchSystemMetricsWithContext(parentCtx context.Context) (*types.SystemMetrics, error) {
	if c.nodeName == "" {
		return nil, fmt.Errorf("node name not set; call DiscoverNodeName first")
	}

	// Create context with scrape timeout
	ctx, cancel := context.WithTimeout(parentCtx, c.scrapeTimeout)
	defer cancel()

	var metrics *types.SystemMetrics

	err := c.doWithRetry(ctx, "FetchSystemMetrics", func(ctx context.Context) error {
		url := fmt.Sprintf("%s/_node/%s/_system", c.baseURL, c.nodeName)

		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("HTTP request failed: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			return &httpError{statusCode: resp.StatusCode, body: string(body)}
		}

		var m types.SystemMetrics
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
		metrics = &m
		return nil
	})

	return metrics, err
}

// FetchActiveTasks fetches active tasks from CouchDB.
func (c *Client) FetchActiveTasks() ([]types.ActiveTask, error) {
	return c.FetchActiveTasksWithContext(context.Background())
}

// FetchActiveTasksWithContext fetches active tasks from CouchDB with context support.
func (c *Client) FetchActiveTasksWithContext(parentCtx context.Context) ([]types.ActiveTask, error) {
	// Create context with scrape timeout
	ctx, cancel := context.WithTimeout(parentCtx, c.scrapeTimeout)
	defer cancel()

	var tasks []types.ActiveTask

	err := c.doWithRetry(ctx, "FetchActiveTasks", func(ctx context.Context) error {
		url := fmt.Sprintf("%s/_active_tasks", c.baseURL)

		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("HTTP request failed: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			return &httpError{statusCode: resp.StatusCode, body: string(body)}
		}

		var activeTasks []types.ActiveTask
		if err := json.NewDecoder(resp.Body).Decode(&activeTasks); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
		tasks = activeTasks
		return nil
	})

	return tasks, err
}

// IsReady checks if the client has successfully discovered the node name
// and can connect to CouchDB.
func (c *Client) IsReady() bool {
	return c.nodeName != ""
}

// HealthCheck performs a basic health check against CouchDB.
func (c *Client) HealthCheck() error {
	return c.HealthCheckWithContext(context.Background())
}

// HealthCheckWithContext performs a basic health check against CouchDB with context support.
func (c *Client) HealthCheckWithContext(parentCtx context.Context) error {
	// Use a shorter timeout for health checks (don't use full scrape timeout)
	ctx, cancel := context.WithTimeout(parentCtx, c.scrapeTimeout)
	defer cancel()

	return c.doWithRetry(ctx, "HealthCheck", func(ctx context.Context) error {
		url := fmt.Sprintf("%s/", c.baseURL)

		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("health check failed: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return &httpError{statusCode: resp.StatusCode, body: fmt.Sprintf("health check returned status %d", resp.StatusCode)}
		}

		return nil
	})
}
