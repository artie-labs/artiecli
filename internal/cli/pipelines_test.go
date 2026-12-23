package cli

import "testing"

func TestPipelinesList(t *testing.T) {
	fake := newFakeAPI(t, map[string]string{"GET /pipelines": pipelineRow})
	{
		got := runCLI(t, "pipelines", "list")
		assertCode(t, got, 0)
		assertContains(t, got.stdout, "NAME", "orders", "running", "postgresql", ordersUUID)
		assertEqual(t, got.stderr, "")
		assertEqual(t, fake.requests[0], "GET /pipelines")
	}
	{
		// JSON is the API's own body, untouched.
		got := runCLI(t, "pipelines", "list", "--json")
		assertCode(t, got, 0)
		assertEqual(t, got.stdout, pipelineRow+"\n")
	}
}

func TestExitCodes(t *testing.T) {
	fake := newFakeAPI(t, map[string]string{"GET /pipelines": pipelineRow})
	{
		got := runCLI(t, "--version")
		assertCode(t, got, 0)
		assertEqual(t, got.stdout, "artie version test\n")
	}
	for _, args := range [][]string{
		{"nope"},
		{"pipelines", "nope"},
		{"pipelines", "list", "extra"},
		{"pipelines", "list", "--nope"},
	} {
		got := runCLI(t, args...)
		assertCode(t, got, 2)
		assertEqual(t, got.stdout, "")
		assertContains(t, got.stderr, "artie: ")
	}
	{
		t.Setenv("ARTIE_API_KEY", "")
		got := runCLI(t, "pipelines", "list")
		assertCode(t, got, 1)
		assertContains(t, got.stderr, "ARTIE_API_KEY")
	}
	assertEqual(t, len(fake.requests), 0)
	{
		// A refused key fails on stderr only, so a pipe into jq gets nothing.
		t.Setenv("ARTIE_API_KEY", "wrong")
		got := runCLI(t, "pipelines", "list", "--json")
		assertCode(t, got, 1)
		assertEqual(t, got.stdout, "")
		assertContains(t, got.stderr, "401", "not authenticated")
	}
}
