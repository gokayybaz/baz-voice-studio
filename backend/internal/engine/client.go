// Package engine is the backend's client for the Python AI engine.
// The HTTP client and models are generated from contracts/engine.openapi.yaml.
package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine/enginegen"
)

var (
	// ErrNoToken means BAZ_ENGINE_TOKEN is not configured.
	ErrNoToken = errors.New("BAZ_ENGINE_TOKEN tanımlı değil; repo kökünde 'make setup' çalıştırın")
	// ErrUnauthorized means the engine rejected the token.
	ErrUnauthorized = errors.New("engine token'ı reddetti; backend ve engine aynı BAZ_ENGINE_TOKEN değerini kullanmalı")
)

// Client calls the AI engine.
type Client struct {
	api   *enginegen.ClientWithResponses
	token string
}

// NewClient creates a client. baseURL includes the version prefix (…/v1).
func NewClient(baseURL, token string) (*Client, error) {
	httpClient := &http.Client{
		Timeout: 30 * time.Second,
		// Never follow redirects: the request carries the shared token.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	c := &Client{token: token}
	api, err := enginegen.NewClientWithResponses(baseURL,
		enginegen.WithHTTPClient(httpClient),
		enginegen.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Bearer "+c.token)
			return nil
		}))
	if err != nil {
		return nil, fmt.Errorf("engine istemcisi oluşturulamadı: %w", err)
	}
	c.api = api
	return c, nil
}

// Health returns the engine's health report.
func (c *Client) Health(ctx context.Context) (*enginegen.EngineHealth, error) {
	if c.token == "" {
		return nil, ErrNoToken
	}
	resp, err := c.api.GetEngineHealthWithResponse(ctx)
	if err != nil {
		return nil, fmt.Errorf("engine'e ulaşılamadı: %w", err)
	}
	switch {
	case resp.JSON200 != nil:
		return &resp.JSON200.Data, nil
	case resp.StatusCode() == http.StatusUnauthorized:
		return nil, ErrUnauthorized
	default:
		return nil, fmt.Errorf("engine beklenmeyen yanıt verdi: HTTP %d", resp.StatusCode())
	}
}

// Ping checks that the engine is up and accepts our token (health check).
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Health(ctx)
	return err
}
