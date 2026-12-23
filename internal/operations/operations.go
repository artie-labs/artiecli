// Package operations lists every operation of the Artie API, from a table generated out of its OpenAPI spec.
package operations

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed operations.json
var embedded []byte

type Table struct {
	SpecVersion string      `json:"specVersion"`
	Operations  []Operation `json:"operations"`
}

type Operation struct {
	ID      string `json:"id"`
	Method  string `json:"method"`
	Path    string `json:"path"`
	Summary string `json:"summary"`
	// NeedsConfirmation is true for operations that are, or might be, destructive.
	NeedsConfirmation bool `json:"needsConfirmation"`
	// ReturnsCredentials means the answer can hold passwords or keys.
	ReturnsCredentials bool        `json:"returnsCredentials"`
	Parameters         []Parameter `json:"parameters,omitempty"`
	// Body is nil when the operation takes none.
	Body *Body `json:"body,omitempty"`
	// Response names the fields of the answer, like items[].uuid, down to two levels.
	Response []string `json:"response,omitempty"`
}

type Parameter struct {
	Name string `json:"name"`
	// In is path or query.
	In       string `json:"in"`
	Required bool   `json:"required"`
}

type Body struct {
	Required bool    `json:"required"`
	Fields   []Field `json:"fields"`
}

type Field struct {
	Name     string   `json:"name"`
	Required bool     `json:"required,omitempty"`
	Enum     []string `json:"enum,omitempty"`
}

var load = sync.OnceValue(func() Table {
	var table Table
	if err := json.Unmarshal(embedded, &table); err != nil {
		panic(fmt.Sprintf("the embedded operations.json is damaged: %v", err))
	}
	return table
})

// All returns every operation, sorted by ID.
func All() []Operation {
	return load().Operations
}
