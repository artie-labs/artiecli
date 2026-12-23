package main

import (
	"reflect"
	"slices"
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
      requestBody: {required: true, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}
      responses:
        "200": {content: {application/json: {schema: {properties: {items: {type: array, items: {$ref: '#/components/schemas/Thing'}}}}}}}
        "400": {content: {application/json: {schema: {properties: {error: {type: string}}}}}}
      x-artie-mcp: {destructiveHint: true, outputSensitivity: restricted-credentials}
    get:
      operationId: thing_detail
      x-artie-mcp: {destructiveHint: false, outputSensitivity: none}
components:
  schemas:
    Thing:
      required: [status]
      properties:
        status: {$ref: '#/components/schemas/Status'}
        parent: {$ref: '#/components/schemas/Thing'}
    Status: {type: string, enum: [paused, running]}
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

func TestGenerate_Fields(t *testing.T) {
	table, err := generate([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	update := table.Operations[1]

	// A schema that contains itself stops at the second level.
	status := operations.Field{Name: "status", Required: true, Enum: []string{"paused", "running"}}
	parentStatus := status
	parentStatus.Name = "parent.status"
	want := []operations.Field{{Name: "parent"}, {Name: "parent.parent"}, parentStatus, status}
	if !reflect.DeepEqual(update.Body.Fields, want) {
		t.Errorf("body fields = %+v, want %+v", update.Body.Fields, want)
	}
	if !slices.Equal(update.Response, []string{"items", "items[].parent", "items[].status"}) {
		t.Errorf("response fields = %v, want only those of the 200", update.Response)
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
