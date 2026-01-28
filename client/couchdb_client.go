// Package client provides an HTTP client for interacting with CouchDB's _system endpoint.
package client

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/feedme/couchdb-system-metrics-exporter/types"
)

// Client is an HTTP client for CouchDB.
type Client struct {
	baseURL    string
	nodeName   string
	httpClient *http.Client
}

// NewClient creates a new CouchDB client.
func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

// DiscoverNodeName discovers the CouchDB node name by querying /_membership
// and matching the hostname against the returned nodes.
func (c *Client) DiscoverNodeName(hostname string) error {
	membership, err := c.fetchMembership()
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

// fetchMembership fetches the cluster membership information.
func (c *Client) fetchMembership() (*types.Membership, error) {
	url := fmt.Sprintf("%s/_membership", c.baseURL)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status code %d: %s", resp.StatusCode, string(body))
	}

	var membership types.Membership
	if err := json.NewDecoder(resp.Body).Decode(&membership); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &membership, nil
}

// FetchSystemMetrics fetches the _system metrics from CouchDB.
func (c *Client) FetchSystemMetrics() (*types.SystemMetrics, error) {
	if c.nodeName == "" {
		return nil, fmt.Errorf("node name not set; call DiscoverNodeName first")
	}

	url := fmt.Sprintf("%s/_node/%s/_system", c.baseURL, c.nodeName)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status code %d: %s", resp.StatusCode, string(body))
	}

	var metrics types.SystemMetrics
	if err := json.NewDecoder(resp.Body).Decode(&metrics); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &metrics, nil
}

// IsReady checks if the client has successfully discovered the node name
// and can connect to CouchDB.
func (c *Client) IsReady() bool {
	return c.nodeName != ""
}

// HealthCheck performs a basic health check against CouchDB.
func (c *Client) HealthCheck() error {
	url := fmt.Sprintf("%s/", c.baseURL)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check returned status %d", resp.StatusCode)
	}

	return nil
}
