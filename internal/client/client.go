// Package client sends requests to the Artie API.
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const requestTimeout = 60 * time.Second

type Client struct {
	baseURL    string
	apiKey     string
	userAgent  string
	httpClient *http.Client
}

func New(baseURL, apiKey, version string) Client {
	return Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		// The API can show connector secrets to the Terraform provider's User-Agent, so never copy that one.
		userAgent: "artie-cli/" + version,
		httpClient: &http.Client{
			Timeout: requestTimeout,
			// The API does not redirect. Following one could send the key or repeat a write somewhere else.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Do sends one request and returns the response body. It never retries, because a write might have gone through.
func (client Client) Do(ctx context.Context, method, path string) ([]byte, error) {
	// 1. Send the request.
	req, err := http.NewRequestWithContext(ctx, method, client.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to build the request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+client.apiKey)
	req.Header.Set("User-Agent", client.userAgent)

	resp, err := client.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the Artie API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read the API's response: %w", err)
	}

	// 2. Turn anything but a success into an error.
	if resp.StatusCode >= http.StatusMultipleChoices {
		return nil, buildError(resp.StatusCode, out)
	}
	return out, nil
}

func buildError(statusCode int, body []byte) error {
	var response struct {
		Error string `json:"error"`
	}
	// A gateway in front of the API answers with HTML, so a body that doesn't parse falls back to the status text.
	if err := json.Unmarshal(body, &response); err != nil || response.Error == "" {
		return fmt.Errorf("the API answered %s (HTTP %d)", http.StatusText(statusCode), statusCode)
	}
	return fmt.Errorf("%s (HTTP %d)", response.Error, statusCode)
}
