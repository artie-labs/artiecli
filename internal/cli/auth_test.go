package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func savedLogin(t *testing.T) string {
	t.Helper()
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func typeKey(key string) Terminal {
	return Terminal{
		In:         strings.NewReader(""),
		ReadSecret: func() (string, error) { return key, nil },
	}
}

func TestAuthLogin(t *testing.T) {
	fake := newFakeAPI(t, map[string]string{"GET /pipelines": pipelineRow})
	t.Setenv("ARTIE_API_KEY", "")
	path := savedLogin(t)
	{
		// A refused key is not saved.
		got := runWithTerminal(t, typeKey("arsk_wrong"), "auth", "login")
		assertCode(t, got, 1)
		assertContains(t, got.stderr, "not authenticated")
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("a refused key was saved to %s", path)
		}
	}
	{
		// The new file is private even when an older one was readable by everyone.
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := runWithTerminal(t, typeKey(testKey+"\n"), "auth", "login")
		assertCode(t, got, 0)
		assertNoKey(t, got)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		assertEqual(t, info.Mode().Perm(), os.FileMode(0o600))
	}
	{
		assertCode(t, runCLI(t, "pipelines", "list"), 0)
		got := runCLI(t, "auth", "status")
		assertCode(t, got, 0)
		assertContains(t, got.stdout, path)
		assertNoKey(t, got)
	}
	{
		// The environment variable wins over the saved key.
		t.Setenv("ARTIE_API_KEY", "arsk_wrong")
		assertCode(t, runCLI(t, "pipelines", "list"), 1)
		t.Setenv("ARTIE_API_KEY", "")
	}
	{
		assertCode(t, runCLI(t, "auth", "logout"), 0)
		assertCode(t, runCLI(t, "auth", "logout"), 0)
		sent := len(fake.requests)
		got := runCLI(t, "auth", "status")
		assertCode(t, got, 1)
		assertContains(t, got.stderr, "artie auth login")
		assertEqual(t, len(fake.requests), sent)
	}
}

func TestAuthLogin_FromPipe(t *testing.T) {
	newFakeAPI(t, map[string]string{"GET /pipelines": pipelineRow})
	t.Setenv("ARTIE_API_KEY", "")
	{
		got := runWithTerminal(t, Terminal{In: strings.NewReader(testKey + "\n")}, "auth", "login")
		assertCode(t, got, 0)
		assertNoKey(t, got)
	}
	{
		got := runCLI(t, "auth", "login")
		assertCode(t, got, 1)
		assertContains(t, got.stderr, "no API key")
	}
}

func TestAuthLogin_LimitedKey(t *testing.T) {
	// A key limited to other scopes is real, so it is saved.
	fake := newFakeAPI(t, nil)
	fake.status = http.StatusForbidden
	got := runWithTerminal(t, typeKey(testKey), "auth", "login")
	assertCode(t, got, 0)
	assertContains(t, got.stderr, "refused to list pipelines: the API answered Forbidden", "ARTIE_API_KEY is set")
}

func assertNoKey(t *testing.T, got result) {
	t.Helper()
	if strings.Contains(got.stdout+got.stderr, testKey) {
		t.Errorf("the API key was printed:\n%s%s", got.stdout, got.stderr)
	}
}
