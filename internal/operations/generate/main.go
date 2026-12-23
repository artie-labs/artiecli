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
	Paths map[string]map[string]operation `yaml:"paths"`
}

type operation struct {
	ID          string                 `yaml:"operationId"`
	Summary     string                 `yaml:"summary"`
	Parameters  []operations.Parameter `yaml:"parameters"`
	RequestBody *operations.Body       `yaml:"requestBody"`
	Labels      struct {
		Destructive       *bool  `yaml:"destructiveHint"`
		OutputSensitivity string `yaml:"outputSensitivity"`
	} `yaml:"x-artie-mcp"`
}

func main() {
	spec, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	table, err := generate(spec)
	if err != nil {
		log.Fatal(err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", " ")
	if err := encoder.Encode(table); err != nil {
		log.Fatal(err)
	}
}

func generate(spec []byte) (operations.Table, error) {
	var doc document
	if err := yaml.Unmarshal(spec, &doc); err != nil {
		return operations.Table{}, fmt.Errorf("failed to parse the spec: %w", err)
	}

	table := operations.Table{SpecVersion: doc.Info.Version}
	for path, methods := range doc.Paths {
		for method, op := range methods {
			converted, err := op.convert(strings.ToUpper(method), path)
			if err != nil {
				return operations.Table{}, fmt.Errorf("%s %s: %w", method, path, err)
			}
			table.Operations = append(table.Operations, converted)
		}
	}
	slices.SortFunc(table.Operations, func(left, right operations.Operation) int { return cmp.Compare(left.ID, right.ID) })
	return table, nil
}

func (op operation) convert(method, path string) (operations.Operation, error) {
	converted := operations.Operation{
		ID: op.ID, Method: method, Path: path, Summary: op.Summary, Parameters: op.Parameters, Body: op.RequestBody,
	}
	// A missing label would make a dangerous operation look safe, so refuse the spec instead.
	if op.ID == "" {
		return converted, errors.New("it has no operationId")
	}
	if op.Labels.Destructive == nil {
		return converted, errors.New("it has no destructiveHint")
	}
	converted.Destructive = *op.Labels.Destructive

	switch op.Labels.OutputSensitivity {
	case "none":
	case "restricted-credentials":
		converted.ReturnsCredentials = true
	default:
		return converted, fmt.Errorf("unknown outputSensitivity %q", op.Labels.OutputSensitivity)
	}
	return converted, nil
}
