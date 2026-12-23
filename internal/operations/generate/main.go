// Command generate turns the Artie API's OpenAPI spec into operations.json. The spec comes from the dashboard repo:
//
//	go run ./internal/operations/generate < openapi.yaml > internal/operations/operations.json
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/artie-labs/artiecli/internal/operations"
)

type document struct {
	Info struct {
		Version string `yaml:"version"`
	} `yaml:"info"`
	Paths      map[string]map[string]operation `yaml:"paths"`
	Components struct {
		Schemas map[string]schema `yaml:"schemas"`
	} `yaml:"components"`
}

type operation struct {
	ID          string                 `yaml:"operationId"`
	Summary     string                 `yaml:"summary"`
	Parameters  []operations.Parameter `yaml:"parameters"`
	RequestBody *body                  `yaml:"requestBody"`
	Responses   map[string]body        `yaml:"responses"`
	Labels      struct {
		Destructive       *bool  `yaml:"destructiveHint"`
		ReadOnly          *bool  `yaml:"readOnlyHint"`
		Exposure          string `yaml:"exposure"`
		OutputSensitivity string `yaml:"outputSensitivity"`
	} `yaml:"x-artie-mcp"`
}

type body struct {
	Required bool `yaml:"required"`
	Content  map[string]struct {
		Schema schema `yaml:"schema"`
	} `yaml:"content"`
}

type schema struct {
	Ref        string            `yaml:"$ref"`
	Enum       []string          `yaml:"enum"`
	Required   []string          `yaml:"required"`
	Properties map[string]schema `yaml:"properties"`
	Items      *schema           `yaml:"items"`
}

// maxDepth keeps the table small and stops at schemas that contain themselves.
const maxDepth = 2

func main() {
	table, err := generate(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", " ")
	if err := encoder.Encode(table); err != nil {
		log.Fatal(err)
	}
}

func generate(spec io.Reader) (operations.Table, error) {
	var doc document
	if err := yaml.NewDecoder(spec).Decode(&doc); err != nil {
		return operations.Table{}, fmt.Errorf("failed to parse the spec: %w", err)
	}

	table := operations.Table{SpecVersion: doc.Info.Version}
	for path, methods := range doc.Paths {
		for method, op := range methods {
			converted, err := doc.convert(op, strings.ToUpper(method), path)
			if err != nil {
				return operations.Table{}, fmt.Errorf("%s %s: %w", method, path, err)
			}
			table.Operations = append(table.Operations, converted)
		}
	}
	slices.SortFunc(table.Operations, func(left, right operations.Operation) int { return cmp.Compare(left.ID, right.ID) })
	return table, nil
}

func (doc document) convert(op operation, method, path string) (operations.Operation, error) {
	converted := operations.Operation{
		ID: op.ID, Method: method, Path: path, Summary: op.Summary,
	}
	if op.RequestBody != nil {
		converted.Body = &operations.Body{Required: op.RequestBody.Required, Fields: doc.fieldsOf(*op.RequestBody)}
	}
	for _, status := range slices.Sorted(maps.Keys(op.Responses)) {
		if strings.HasPrefix(status, "2") {
			for _, field := range doc.fieldsOf(op.Responses[status]) {
				converted.Response = append(converted.Response, field.Name)
			}
		}
	}

	// This one adds connector passwords to an answer that is labelled as having none.
	converted.Parameters = slices.DeleteFunc(op.Parameters, func(parameter operations.Parameter) bool {
		return parameter.Name == "includeRelatedObjects"
	})
	// A missing label would make a dangerous operation look safe, so refuse the spec instead.
	if op.ID == "" || slices.Contains([]*bool{op.Labels.Destructive, op.Labels.ReadOnly}, nil) {
		return converted, errors.New("it has no operationId, destructiveHint or readOnlyHint")
	}
	// Writes that the spec leaves out of MCP were never reviewed for being destructive, so assume they are.
	unreviewed := op.Labels.Exposure != "exposed" && !*op.Labels.ReadOnly
	converted.NeedsConfirmation = unreviewed || *op.Labels.Destructive

	switch op.Labels.OutputSensitivity {
	case "none":
	case "restricted-credentials":
		converted.ReturnsCredentials = true
	default:
		return converted, fmt.Errorf("unknown outputSensitivity %q", op.Labels.OutputSensitivity)
	}
	return converted, nil
}

func (doc document) fieldsOf(message body) []operations.Field {
	return doc.fields(message.Content["application/json"].Schema, "", maxDepth)
}

// fields lists a schema's properties by dotted name, following references and arrays.
func (doc document) fields(parent schema, prefix string, depth int) []operations.Field {
	parent = doc.resolve(parent)
	if parent.Items != nil {
		return doc.fields(*parent.Items, strings.TrimSuffix(prefix, ".")+"[].", depth)
	}
	if depth == 0 {
		return nil
	}

	var fields []operations.Field
	for _, name := range slices.Sorted(maps.Keys(parent.Properties)) {
		property := parent.Properties[name]
		fields = append(fields, operations.Field{
			Name:     prefix + name,
			Required: slices.Contains(parent.Required, name),
			Enum:     doc.resolve(property).Enum,
		})
		fields = append(fields, doc.fields(property, prefix+name+".", depth-1)...)
	}
	return fields
}

func (doc document) resolve(reference schema) schema {
	if reference.Ref == "" {
		return reference
	}
	return doc.Components.Schemas[strings.TrimPrefix(reference.Ref, "#/components/schemas/")]
}
