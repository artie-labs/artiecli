package cli

import (
	"strings"
	"testing"
)

const (
	statusPath     = "POST /pipelines/" + ordersUUID + "/status"
	backfillPath   = "POST /pipelines/" + ordersUUID + "/backfill"
	customersTable = "aaaaaaaa-0000-4000-8000-000000000001"
	archiveTable   = "aaaaaaaa-0000-4000-8000-000000000003"
)

func newChangeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	fake := newFakeAPI(t, readRoutes())
	fake.routes[statusPath] = `{"pipeline":{"name":"orders","status":"paused"}}`
	fake.routes[backfillPath] = ""
	return fake
}

func answering(text string) Terminal {
	return Terminal{In: strings.NewReader(text), IsInteractive: true}
}

func TestPauseAndResume(t *testing.T) {
	fake := newChangeAPI(t)
	{
		got := runCLI(t, "pipelines", "pause", "orders", "--yes")
		assertCode(t, got, 0)
		assertContains(t, got.stdout, "orders is now paused")
		assertEqual(t, fake.lastRequest(), statusPath+` {"status":"paused"}`)
	}
	{
		// Resuming is not asked about, so a script needs no --yes.
		fake.routes[statusPath] = `{"pipeline":{"name":"orders","status":"running"}}`
		got := runCLI(t, "pipelines", "resume", ordersUUID, "--json")
		assertCode(t, got, 0)
		assertEqual(t, got.stdout, fake.routes[statusPath]+"\n")
		assertEqual(t, fake.lastRequest(), statusPath+` {"status":"running"}`)
	}
}

func TestBackfill(t *testing.T) {
	fake := newChangeAPI(t)
	{
		// Tables are given by name, by schema.name or by uuid, and a repeat is sent once.
		got := runCLI(t, "pipelines", "backfill", "orders", "--tables", "customers,archive.items,"+customersTable, "--yes")
		assertCode(t, got, 0)
		assertContains(t, got.stdout, "public.customers, archive.items (paused, this resumes it)")
		assertEqual(t, fake.lastRequest(), backfillPath+` {"tableUUIDs":["`+customersTable+`","`+archiveTable+`"],"beforeBackfill":""}`)
	}
	{
		// With --json there is no body to print, so stdout stays empty.
		got := runCLI(t, "pipelines", "backfill", "orders", "--tables", "customers", "--yes", "--json")
		assertCode(t, got, 0)
		assertEqual(t, got.stdout, "")
	}
	fake.requests = nil
	{
		got := runCLI(t, "pipelines", "backfill", "orders", "--tables", "items", "--yes")
		assertCode(t, got, 1)
		assertContains(t, got.stderr, "public.items", "archive.items")
	}
	for from, reason := range map[string]string{
		`"status":"backfilling"`:                      "already backfilling",
		`"status":"ready_to_backfill"`:                "already backfilling",
		`"status":"paused","disableReplication":true`: "is paused",
	} {
		// The API skips these and still answers with success, so one of them stops the whole command.
		fake.routes[orderPath] = strings.Replace(orderDetail, `"status":"paused"`, from, 1)
		got := runCLI(t, "pipelines", "backfill", "orders", "--tables", "customers,archive.items", "--yes")
		assertCode(t, got, 1)
		assertContains(t, got.stderr, "archive.items", reason)
	}
	{
		got := runCLI(t, "pipelines", "backfill", "orders", "--tables", "customers,nope", "--yes")
		assertCode(t, got, 1)
		assertContains(t, got.stderr, `no table named "nope"`)
	}
	assertNotSent(t, fake, "POST")
}

func TestChanges_NeedConfirmation(t *testing.T) {
	fake := newChangeAPI(t)
	pause := []string{"pipelines", "pause", "orders"}
	backfill := []string{"pipelines", "backfill", "orders", "--tables", "customers"}
	remove := []string{"api", "pipeline_delete", "uuid=" + ordersUUID}
	for _, command := range [][]string{pause, backfill, remove} {
		// A script without --yes sends nothing at all, not even the lookup by name.
		got := runCLI(t, command...)
		assertCode(t, got, 2)
		assertContains(t, got.stderr, "--yes")
	}
	assertCode(t, runCLI(t, "pipelines", "backfill", "orders", "--yes"), 2)
	assertEqual(t, len(fake.requests), 0)

	for _, answer := range []string{"n\n", "\n", ""} {
		got := runWithTerminal(t, answering(answer), pause...)
		assertCode(t, got, 2)
		assertContains(t, got.stderr, "Pause orders? [y/N]", "nothing was changed")
		assertContains(t, runWithTerminal(t, answering(answer), backfill...).stderr, "Backfill public.customers in orders? [y/N]")
		assertContains(t, runWithTerminal(t, answering(answer), remove...).stderr, "Delete pipeline: DELETE /pipelines/"+ordersUUID)
	}
	assertNotSent(t, fake, "POST")
	assertNotSent(t, fake, "DELETE")

	assertCode(t, runWithTerminal(t, answering("y\n"), pause...), 0)
	assertEqual(t, fake.lastRequest(), statusPath+` {"status":"paused"}`)
}

func assertNotSent(t *testing.T, fake *fakeAPI, method string) {
	t.Helper()
	for _, request := range fake.requests {
		if strings.HasPrefix(request, method) {
			t.Errorf("%s was sent", request)
		}
	}
}
