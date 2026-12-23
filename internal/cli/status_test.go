package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const (
	orderPath   = "GET /pipelines/" + ordersUUID
	orderDetail = `{"uuid":"328eed03-a430-4547-98c8-6918003a88a0","name":"orders","status":"running","sourceType":"postgresql",
		"lastDeployError":"no\u001b[2J space","tables":[
			{"uuid":"aaaaaaaa-0000-4000-8000-000000000001","schema":"public","name":"customers","status":"streaming"},
			{"uuid":"aaaaaaaa-0000-4000-8000-000000000002","schema":"public","name":"items","status":"streaming"},
			{"uuid":"aaaaaaaa-0000-4000-8000-000000000003","schema":"archive","name":"items","status":"paused"}
		]}`
)

// readRoutes has one repeated error and one that is older than the 24 hours the commands look at by default.
func readRoutes() map[string]string {
	at := func(age time.Duration) string { return time.Now().Add(-age).Format(time.RFC3339Nano) }
	return map[string]string{
		"GET /pipelines":     pipelineRow,
		orderPath:            orderDetail,
		orderPath + "/usage": `{"tableStats":[{"tableName":"customers","count":1200},{"tableName":"items","count":34}]}`,
		orderPath + "/error-logs?limit=500": `{"items":[
			{"uuid":"1","service":"reader","table":"items","schema":"public","errorDetail":"broken\npipe","timestamp":"` + at(2*time.Hour) + `"},
			{"uuid":"2","service":"reader","table":"items","schema":"public","errorDetail":"broken\npipe","timestamp":"` + at(time.Hour) + `"},
			{"uuid":"3","service":"transfer","message":"old news","createdAt":"` + at(48*time.Hour) + `"}
		]}`,
	}
}

func decode[Value any](t *testing.T, got result) Value {
	t.Helper()
	assertCode(t, got, 0)
	var value Value
	if err := json.Unmarshal([]byte(got.stdout), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestPipelinesGet(t *testing.T) {
	fake := newFakeAPI(t, readRoutes())
	{
		got := runCLI(t, "pipelines", "get", "ORDERS")
		assertCode(t, got, 0)
		assertContains(t, got.stdout, "orders", "running", "public.customers", "archive.items", "paused")
	}
	{
		// A uuid is used as is, without listing pipelines first.
		fake.requests = nil
		got := runCLI(t, "pipelines", "get", ordersUUID, "--json")
		assertCode(t, got, 0)
		assertEqual(t, got.stdout, orderDetail+"\n")
		assertEqual(t, strings.Join(fake.requests, ","), orderPath)
	}
}

func TestFindPipeline_Refusals(t *testing.T) {
	fake := newFakeAPI(t, readRoutes())
	{
		// Two pipelines share the name, so both are listed and neither is used.
		got := runCLI(t, "pipelines", "get", "dupe")
		assertCode(t, got, 1)
		assertEqual(t, got.stdout, "")
		assertContains(t, got.stderr, "0e6441a9-4fbd-4239-bcf3-2ce6c3ab97b3", "11308057-e413-473f-8734-0921cbb31b7b", "2026-08-18")
	}
	{
		got := runCLI(t, "pipelines", "get", "order")
		assertCode(t, got, 1)
		assertContains(t, got.stderr, `no pipeline is named "order"`, "similar names: orders")
	}
	assertEqual(t, strings.Join(fake.requests, ","), "GET /pipelines,GET /pipelines")
}

func TestPipelinesErrors(t *testing.T) {
	fake := newFakeAPI(t, readRoutes())
	{
		got := runCLI(t, "pipelines", "errors", "orders")
		assertCode(t, got, 0)
		assertContains(t, got.stdout, "x2", "reader", "public.items", "broken pipe", "1 distinct error")
	}
	{
		groups := decode[[]errorGroup](t, runCLI(t, "pipelines", "errors", "orders", "--since", "72h", "--json"))
		assertEqual(t, len(groups), 2)
		assertEqual(t, groups[0].Count, 2)
		assertEqual(t, groups[0].Last.Sub(groups[0].First).Round(time.Minute), time.Hour)
		assertEqual(t, groups[1].Detail, "old news")
	}
	{
		got := runCLI(t, "pipelines", "errors", "orders", "--since", "1m", "--json")
		assertEqual(t, got.stdout, "[]\n")
	}
	{
		fake.requests = nil
		assertCode(t, runCLI(t, "pipelines", "errors", "orders", "--since", "-1h"), 2)
		assertEqual(t, len(fake.requests), 0)
	}
	{
		// A full page means the API may have more.
		log := `{"uuid":"1","errorDetail":"loop","createdAt":"` + time.Now().Format(time.RFC3339) + `"}`
		fake.routes[orderPath+"/error-logs?limit=500"] = `{"items":[` + strings.Repeat(log+",", 499) + log + `]}`
		assertContains(t, runCLI(t, "pipelines", "errors", "orders").stderr, "latest 500 errors")
	}
}

func TestPipelinesStatus(t *testing.T) {
	fake := newFakeAPI(t, readRoutes())
	{
		got := runCLI(t, "pipelines", "status", "orders")
		assertCode(t, got, 0)
		assertContains(t, got.stdout, "Status: running", "Last deploy failed: no [2J space", "Tables streaming: 2",
			"Tables paused: 1", ": 1234", "x2", "Alerts: not included")
	}
	{
		summary := decode[pipelineSummary](t, runCLI(t, "pipelines", "status", "orders", "--json"))
		assertEqual(t, summary.UUID, ordersUUID)
		assertEqual(t, summary.RowsProcessed, 1234)
		assertEqual(t, summary.Tables["streaming"], 2)
		assertEqual(t, len(summary.Errors), 1)
	}
	{
		// A deploy that is still running replaces the last one's error.
		fake.routes[orderPath] = strings.Replace(orderDetail, `"lastDeployError"`, `"isDeploying":true,"lastDeployError"`, 1)
		got := runCLI(t, "pipelines", "status", "orders")
		assertContains(t, got.stdout, "A deploy is running")
		assertEqual(t, strings.Contains(got.stdout, "Last deploy failed"), false)
	}
}
