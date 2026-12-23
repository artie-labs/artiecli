package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/artie-labs/artiecli/internal/operations"
)

const deletePipeline = "DELETE /pipelines/" + ordersUUID

func TestAPIList(t *testing.T) {
	all := decode[[]operations.Operation](t, runCLI(t, "api", "list", "--json"))
	assertEqual(t, len(all), len(operations.All()))

	got := runCLI(t, "api", "list", "ERROR_logs")
	assertCode(t, got, 0)
	assertContains(t, got.stdout, "pipeline_error_logs", "GET", "/pipelines/{uuid}/error-logs")
	assertEqual(t, strings.Count(got.stdout, "\n"), 2)
}

func TestAPICall(t *testing.T) {
	fake := newFakeAPI(t, readRoutes())
	fake.routes["POST /pipelines/"+ordersUUID+"/status"] = `{"pipeline":{"name":"orders",  "status":"paused"}}`
	fake.routes[deletePipeline] = ""
	fake.routes["GET /connectors/"+ordersUUID] = `{}`
	assertCode(t, runCLI(t, "api", "connector_detail", "uuid="+ordersUUID, "--show-secrets"), 0)
	{
		fake.requests = nil
		got := runCLI(t, "api", "pipeline_error_logs", "uuid="+ordersUUID, "limit=500")
		assertCode(t, got, 0)
		assertContains(t, got.stdout, "{\n  \"items\": [")
		assertEqual(t, fake.requests[0], orderPath+"/error-logs?limit=500")
	}
	{
		// The body is sent from a file, and --json prints the answer untouched.
		path := filepath.Join(t.TempDir(), "body.json")
		if err := os.WriteFile(path, []byte(`{"status": "paused"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		got := runCLI(t, "api", "pipeline_update_status", "uuid="+ordersUUID, "--body", "@"+path, "--json")
		assertCode(t, got, 0)
		assertEqual(t, got.stdout, fake.routes["POST /pipelines/"+ordersUUID+"/status"]+"\n")
		assertEqual(t, fake.lastBody, `{"status": "paused"}`)
	}
	{
		got := runCLI(t, "api", "pipeline_delete", "uuid="+ordersUUID, "--yes")
		assertCode(t, got, 0)
		assertEqual(t, got.stdout, "")
		assertContains(t, got.stderr, "nothing to show")
	}
}

func TestAPICall_RefusedBeforeSending(t *testing.T) {
	fake := newFakeAPI(t, readRoutes())
	assertRefused := func(want string, args ...string) {
		t.Helper()
		got := runCLI(t, append([]string{"api"}, args...)...)
		assertCode(t, got, 2)
		assertEqual(t, got.stdout, "")
		assertContains(t, got.stderr, want)
	}
	assertRefused("unknown operation", "pipeline_del")
	assertRefused("needs uuid=<value>", "pipeline_detail")
	assertRefused("needs from=<value>", "pipeline_usage", "uuid="+ordersUUID)
	assertRefused("can't be", "pipeline_detail", "uuid=")
	assertRefused("can't be", "pipeline_detail", "uuid=..")
	// The API decodes %2F before it picks the operation, so this would be a permanent delete.
	assertRefused("can't be", "kafka_cluster_update", "uuid="+ordersUUID+"/permanent-delete", "--body", "{}")
	assertRefused("does not take", "pipeline_detail", "uuid="+ordersUUID, "includeRelatedObjects=true")
	assertRefused("--yes", "kafka_cluster_admin_password_rotate", "uuid="+ordersUUID, "--show-secrets")
	assertRefused("more than once", "pipeline_detail", "uuid=a", "uuid=b")
	assertRefused("needs --body", "pipeline_update_status", "uuid="+ordersUUID)
	assertRefused("not valid JSON", "pipeline_update_status", "uuid="+ordersUUID, "--body", "{status}")
	assertRefused("no such file", "pipeline_update_status", "uuid="+ordersUUID, "--body", "@missing.json")
	assertRefused("takes no --body", "pipeline_detail", "uuid="+ordersUUID, "--body", "{}")
	assertRefused("--yes", "pipeline_delete", "uuid="+ordersUUID)
	assertRefused("--show-secrets", "connector_detail", "uuid="+ordersUUID)
	assertEqual(t, len(fake.requests), 0)
}
