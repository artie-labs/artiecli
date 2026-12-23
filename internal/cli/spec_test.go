package cli

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/artie-labs/artiecli/internal/operations"
)

// checkAgainstSpec fails the test when a request, or the canned answer to it, is not what the API's spec describes.
func checkAgainstSpec(t *testing.T, r *http.Request, body []byte, response string) {
	t.Helper()
	// 1. The method and path belong to an operation.
	// The tests only send uuids, so a mistyped word in the path doesn't pass as a value.
	index := slices.IndexFunc(operations.All(), func(operation operations.Operation) bool {
		pattern := regexp.MustCompile(`\{\w+\}`).ReplaceAllString(operation.Path, `[0-9a-f-]{36}`)
		return operation.Method == r.Method && regexp.MustCompile("^"+pattern+"$").MatchString(r.URL.Path)
	})
	if index < 0 {
		t.Errorf("%s %s is not in the spec", r.Method, r.URL.Path)
		return
	}
	operation := operations.All()[index]

	// 2. Its query has every required parameter and no unknown ones.
	checkQuery(t, operation, r.URL.Query())

	// 3. Its body has every required field, no unknown ones, and only allowed values. Only the top level is checked,
	// because the CLI builds no nested bodies.
	if operation.Body != nil {
		checkBody(t, operation, body)
	} else if len(body) > 0 {
		t.Errorf("%s takes no body, got %s", operation.ID, body)
	}

	// 4. The canned answer only has fields the API returns.
	if response != "" {
		var value any
		if err := json.Unmarshal([]byte(response), &value); err != nil {
			t.Error(err)
		}
		checkResponse(t, operation, fieldsOf(value, ""))
	}
}

func checkQuery(t *testing.T, operation operations.Operation, query url.Values) {
	t.Helper()
	for _, parameter := range operation.Parameters {
		if parameter.In == "query" && parameter.Required && !query.Has(parameter.Name) {
			t.Errorf("%s was sent without %s", operation.ID, parameter.Name)
		}
		query.Del(parameter.Name)
	}
	if len(query) > 0 {
		t.Errorf("%s does not take %v", operation.ID, query)
	}
}

func checkBody(t *testing.T, operation operations.Operation, body []byte) {
	t.Helper()
	if len(body) == 0 {
		assertEqual(t, operation.Body.Required, false)
		return
	}
	var values map[string]any
	if err := json.Unmarshal(body, &values); err != nil {
		t.Error(err)
	}
	for _, field := range operation.Body.Fields {
		value, sent := values[field.Name]
		delete(values, field.Name)
		if !sent {
			if field.Required && !strings.Contains(field.Name, ".") {
				t.Errorf("%s was sent without %s", operation.ID, field.Name)
			}
			continue
		}
		if text, isText := value.(string); isText && field.Enum != nil && !slices.Contains(field.Enum, text) {
			t.Errorf("%s does not allow %s=%q", operation.ID, field.Name, text)
		}
	}
	if len(values) > 0 {
		t.Errorf("%s does not take %v", operation.ID, values)
	}
}

func checkResponse(t *testing.T, operation operations.Operation, fields []string) {
	t.Helper()
	for _, field := range fields {
		if !slices.Contains(operation.Response, field) {
			t.Errorf("%s does not return %s", operation.ID, field)
		}
	}
}

func fieldsOf(value any, prefix string) []string {
	var fields []string
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			fields = append(fields, fieldsOf(item, strings.TrimSuffix(prefix, ".")+"[].")...)
		}
	case map[string]any:
		for name, item := range typed {
			fields = append(append(fields, prefix+name), fieldsOf(item, prefix+name+".")...)
		}
	}
	return fields
}

// tagsOf lists the JSON fields a Go type reads.
func tagsOf(kind reflect.Type, prefix string) []string {
	if kind.Kind() == reflect.Slice {
		return tagsOf(kind.Elem(), strings.TrimSuffix(prefix, ".")+"[].")
	}
	var fields []string
	if kind.Kind() != reflect.Struct || kind.PkgPath() == "time" {
		return nil
	}
	for i := range kind.NumField() {
		field := kind.Field(i)
		if field.Anonymous {
			fields = append(fields, tagsOf(field.Type, prefix)...)
			continue
		}
		name := prefix + field.Tag.Get("json")
		fields = append(append(fields, name), tagsOf(field.Type, name+".")...)
	}
	return fields
}

func TestResponseTypesMatchSpec(t *testing.T) {
	check := func(operationID string, response any) {
		t.Helper()
		index := slices.IndexFunc(operations.All(), func(operation operations.Operation) bool { return operation.ID == operationID })
		if index < 0 {
			t.Fatalf("%s is not in the spec", operationID)
		}
		checkResponse(t, operations.All()[index], tagsOf(reflect.TypeOf(response), ""))
	}
	check("pipeline_list", itemList[pipeline]{})
	check("pipeline_detail", pipelineDetail{})
	check("pipeline_error_logs", itemList[errorLog]{})
	check("pipeline_usage", usage{})
	check("pipeline_update_status", statusChange{})
}

func TestOperationPaths(t *testing.T) {
	// Every {name} in a path has a parameter, so no request can go out with a hole in it.
	for _, operation := range operations.All() {
		for _, parameter := range operation.Parameters {
			operation.Path = strings.Replace(operation.Path, "{"+parameter.Name+"}", "", 1)
		}
		if strings.Contains(operation.Path, "{") {
			t.Errorf("%s has no parameter for %s", operation.ID, operation.Path)
		}
	}
}
