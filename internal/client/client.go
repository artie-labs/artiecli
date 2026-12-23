// Package client sends requests to the Artie API.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const requestTimeout = 60 * time.Second

// HTTPError is an answer from the API that is not a success.
type HTTPError struct {
	StatusCode int
	Message    string
}

func (httpError HTTPError) Error() string {
	return fmt.Sprintf("%s (HTTP %d)", httpError.Message, httpError.StatusCode)
}

type Client struct {
	baseURL    string
	apiKey     string
	userAgent  string
	httpClient *http.Client
}

func New(baseURL, apiKey, version string) (Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return Client{}, fmt.Errorf("invalid API URL: %w", err)
	}
	if parsed.Host == "" {
		return Client{}, fmt.Errorf("invalid API URL %q, it must look like https://api.artie.com", baseURL)
	}
	if !keepsKeyPrivate(parsed) {
		return Client{}, fmt.Errorf("invalid API URL %q, it must use https", baseURL)
	}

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
	}, nil
}

// keepsKeyPrivate allows plain http only when the request never leaves this machine.
func keepsKeyPrivate(target *url.URL) bool {
	switch target.Scheme {
	case "https":
		return true
	case "http":
		return slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, target.Hostname())
	default:
		return false
	}
}

// Do sends one request, with body as its JSON, and returns the response body. It never retries, because a write might
// have gone through.
func (client Client) Do(ctx context.Context, method, path string, query url.Values, body []byte) ([]byte, error) {
	// 1. Send the request.
	target := client.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to build the request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+client.apiKey)
	req.Header.Set("User-Agent", client.userAgent)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.httpClient.Do(req)
	if err != nil {
		return nil, noAnswer(method, err)
	}
	defer func() { _ = resp.Body.Close() }()

	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, noAnswer(method, err)
	}

	// 2. Turn anything but a usable success into an error.
	if resp.StatusCode >= http.StatusMultipleChoices {
		return nil, buildError(resp.StatusCode, out)
	}
	if resp.StatusCode == http.StatusOK && !json.Valid(out) {
		return nil, fmt.Errorf("the API answered HTTP 200 but the body is not JSON, check ARTIE_API_URL")
	}
	return out, nil
}

func noAnswer(method string, err error) error {
	var connection *net.OpError
	switch {
	case method == http.MethodGet:
	// The connection never opened, so nothing was sent.
	case errors.As(err, &connection) && connection.Op == "dial":
	default:
		return fmt.Errorf("no answer from the Artie API, the change may have gone through, check before trying again: %w", err)
	}
	return fmt.Errorf("no answer from the Artie API: %w", err)
}

func buildError(statusCode int, body []byte) error {
	var response struct {
		Error string `json:"error"`
	}
	// A gateway in front of the API answers with HTML, so a body that doesn't parse falls back to the status text.
	if err := json.Unmarshal(body, &response); err != nil || response.Error == "" {
		return HTTPError{StatusCode: statusCode, Message: "the API answered " + http.StatusText(statusCode)}
	}
	return HTTPError{StatusCode: statusCode, Message: response.Error}
}
