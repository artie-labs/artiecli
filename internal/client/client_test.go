package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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

		_, err := New(server.URL, "key", "test").Do(t.Context(), http.MethodPost, "/pipelines")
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
}
