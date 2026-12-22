package baileys

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Client communicates with the external Node.js Baileys WhatsApp engine sidecar.
// Each user maps to an isolated session ID (e.g. "user-<id>") so every user keeps their own connected number.
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// EngineHealth describes whether the Baileys sidecar is reachable right now.
type EngineHealth struct {
	Configured bool   `json:"configured"`
	Reachable  bool   `json:"reachable"`
	BaseURL    string `json:"base_url"`
	Message    string `json:"message"`
}

// NewClient creates a Baileys HTTP client with a short timeout suited for dashboard health probes.
func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:  strings.TrimSpace(apiKey),
		http: &http.Client{
			Timeout: 1500 * time.Millisecond,
		},
	}
}

// BaseURL returns the configured Baileys sidecar URL.
func (c *Client) BaseURL() string {
	return c.baseURL
}

// CheckHealth probes GET {baseURL}/health on the Baileys engine sidecar.
func (c *Client) CheckHealth(ctx context.Context) EngineHealth {
	health := EngineHealth{
		Configured: c.baseURL != "",
		BaseURL:    c.baseURL,
	}
	if !health.Configured {
		health.Message = "BAILEYS_BASE_URL is not configured"
		return health
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/health", nil)
	if err != nil {
		health.Message = fmt.Sprintf("invalid engine URL: %v", err)
		return health
	}
	if c.apiKey != "" {
		req.Header.Set("X-API-Key", c.apiKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		health.Message = "Not running yet (connect Baileys Node.js engine to enable QR pairing & sending)"
		return health
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		health.Reachable = true
		var payload struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err == nil && payload.Status != "" {
			health.Message = payload.Status
		} else {
			health.Message = "Engine online"
		}
		return health
	}

	health.Message = fmt.Sprintf("Engine responded with HTTP %d", resp.StatusCode)
	return health
}
