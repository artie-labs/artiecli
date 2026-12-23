package main

import (
	"strings"
	"testing"

	"github.com/artie-labs/artiecli/internal/operations"
)

const spec = `
info: {version: v9}
paths:
  /things/{uuid}:
    post:
      operationId: thing_update
      summary: Update a thing
      parameters:
        - {name: uuid, in: path, required: true, schema: {type: string}}
      requestBody: {required: true}
      x-artie-mcp: {destructiveHint: true, outputSensitivity: restricted-credentials}
    get:
      operationId: thing_detail
      x-artie-mcp: {destructiveHint: false, outputSensitivity: none}
`

func TestGenerate(t *testing.T) {
	table, err := generate([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Operations) != 2 || table.SpecVersion != "v9" {
		t.Fatalf("got %+v, want both operations of v9", table)
	}

	detail, update := table.Operations[0], table.Operations[1]
	if detail.ID != "thing_detail" || detail.Destructive || detail.ReturnsCredentials || detail.Body != nil {
		t.Errorf("got %+v, want a harmless thing_detail first", detail)
	}
	if !update.Destructive || !update.ReturnsCredentials || !update.Body.Required || update.Method != "POST" {
		t.Errorf("got %+v, want a dangerous POST that needs a body", update)
	}
	if update.Parameters[0] != (operations.Parameter{Name: "uuid", In: "path", Required: true}) {
		t.Errorf("got %+v, want a required uuid in the path", update.Parameters)
	}
}

func TestGenerate_RefusesUnlabelledOperations(t *testing.T) {
	// Without its labels a dangerous operation would look safe.
	for _, label := range []string{"destructiveHint: false, ", "outputSensitivity: none", "operationId: thing_detail"} {
		if _, err := generate([]byte(strings.Replace(spec, label, "", 1))); err == nil {
			t.Errorf("a spec without %q was accepted", label)
		}
	}
}
