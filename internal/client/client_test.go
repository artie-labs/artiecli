package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNew_BaseURL(t *testing.T) {
	for _, baseURL := range []string{"https://api.artie.com", "http://localhost:8000", "http://127.0.0.1:8000", "http://[::1]:8000"} {
		if _, err := New(baseURL, "key", "test"); err != nil {
			t.Errorf("New(%q) = %v, want no error", baseURL, err)
		}
	}
	for _, baseURL := range []string{"http://api.artie.com", "http://localhost.evil.com", "ftp://localhost", "api.artie.com", "https://", ""} {
		if _, err := New(baseURL, "key", "test"); err == nil {
			t.Errorf("New(%q) was accepted, want an error", baseURL)
		}
	}
}

func TestDo_LostWrite(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cut" {
			w.Header().Set("Content-Length", "100")
			_ = http.NewResponseController(w).Flush()
		}
		panic(http.ErrAbortHandler)
	}))
	api, err := New(server.URL, "key", "test")
	if err != nil {
		t.Fatal(err)
	}
	// The connection drops after the request arrived, before or during the answer.
	for _, path := range []string{"/drop", "/cut"} {
		_, err = api.Do(t.Context(), http.MethodPost, path, nil, nil)
		if err == nil || !strings.Contains(err.Error(), "may have gone through") {
			t.Errorf("%s: error = %v, want it to say the change may have gone through", path, err)
		}
	}
	// Nothing listens any more, so the request can't have left.
	server.Close()
	_, err = api.Do(t.Context(), http.MethodPost, "/drop", nil, nil)
	if err == nil || strings.Contains(err.Error(), "may have gone through") {
		t.Errorf("error = %v, want a plain connection error", err)
	}
}

func TestDo_Errors(t *testing.T) {
	assertFails := func(status int, body, want string) {
		t.Helper()
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests++
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		defer server.Close()

		api, err := New(server.URL, "key", "test")
		if err != nil {
			t.Fatal(err)
		}
		_, err = api.Do(t.Context(), http.MethodPost, "/pipelines", nil, nil)
		if err == nil {
			t.Fatalf("HTTP %d %q was treated as a success", status, body)
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
		if requests != 1 {
			t.Errorf("HTTP %d was sent %d times, want 1", status, requests)
		}
	}

	assertFails(http.StatusConflict, `{"error":"already paused"}`, "already paused (HTTP 409)")
	// A gateway's HTML page is not dumped on the user.
	assertFails(http.StatusBadGateway, "<html>nginx</html>", "the API answered Bad Gateway (HTTP 502)")
	// A redirect is refused, so the key never follows it.
	assertFails(http.StatusTemporaryRedirect, "", "HTTP 307")
	assertFails(http.StatusOK, "<html>sign in</html>", "not JSON")
}
