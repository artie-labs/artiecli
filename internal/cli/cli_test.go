package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	ordersUUID  = "328eed03-a430-4547-98c8-6918003a88a0"
	testKey     = "arsk_test"
	pipelineRow = `{"items":[
		{"uuid":"328eed03-a430-4547-98c8-6918003a88a0","name":"orders","status":"running","sourceType":"postgresql","createdAt":"2026-09-23T17:45:18Z"},
		{"uuid":"0e6441a9-4fbd-4239-bcf3-2ce6c3ab97b3","name":"Dupe","status":"draft","sourceType":"mysql","createdAt":"2026-08-28T00:35:56Z"},
		{"uuid":"11308057-e413-473f-8734-0921cbb31b7b","name":"dupe","status":"paused","sourceType":"mysql","createdAt":"2026-08-18T20:48:28Z"}
	]}`
)

// fakeAPI answers with canned bodies, keyed by "METHOD /path", and records every request it gets.
type fakeAPI struct {
	t        *testing.T
	routes   map[string]string
	status   int // answers every request with this status when set
	requests []string
	lastBody string
}

func newFakeAPI(t *testing.T, routes map[string]string) *fakeAPI {
	t.Helper()
	fake := &fakeAPI{t: t, routes: routes}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	t.Setenv("ARTIE_API_URL", server.URL)
	t.Setenv("ARTIE_API_KEY", testKey)
	// os.UserConfigDir reads one of these, depending on the system, so a test never touches a real login.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return fake
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	request := r.Method + " " + r.URL.RequestURI()
	f.requests = append(f.requests, request)
	body, _ := io.ReadAll(r.Body)
	f.lastBody = string(body)

	// The API can show secrets to the Terraform provider's User-Agent, so the CLI must send its own.
	assertEqual(f.t, r.Header.Get("User-Agent"), "artie-cli/test")
	if r.Header.Get("Authorization") != "Bearer "+testKey {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"not authenticated"}`))
		return
	}

	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	// The usage window depends on the clock, so its route is matched by path.
	if strings.HasSuffix(r.URL.Path, "/usage") {
		request = r.Method + " " + r.URL.Path
	}
	response, ok := f.routes[request]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
		return
	}
	checkAgainstSpec(f.t, r, body, response)
	if response == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_, _ = w.Write([]byte(response))
}

func (f *fakeAPI) lastRequest() string {
	return f.requests[len(f.requests)-1] + " " + f.lastBody
}

type result struct {
	code           int
	stdout, stderr string
}

// runCLI runs a command the way a script does, with no person at the terminal and nothing on stdin.
func runCLI(t *testing.T, args ...string) result {
	t.Helper()
	return runWithTerminal(t, Terminal{In: strings.NewReader("")}, args...)
}

func runWithTerminal(t *testing.T, terminal Terminal, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	terminal.Out, terminal.Err = &stdout, &stderr
	code := Run(t.Context(), args, "test", terminal)
	return result{code, stdout.String(), stderr.String()}
}

func assertCode(t *testing.T, got result, want int) {
	t.Helper()
	if got.code != want {
		t.Fatalf("exit code = %d, want %d\nstdout: %s\nstderr: %s", got.code, want, got.stdout, got.stderr)
	}
}

func assertContains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing from:\n%s", want, text)
		}
	}
}

func assertEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}
