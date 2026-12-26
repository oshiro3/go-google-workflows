// Package schematest checks emitted YAML against the JSON Schema of Cloud
// Workflows in tests.
//
// testdata/workflows.json is an unmodified copy of
// https://www.schemastore.org/workflows.json (fetched 2026-12-26), which is
// licensed under Apache 2.0. It checks the structure only: expressions are
// strings to it.
//
// The schema is stricter than Workflows about numbers: a number cannot be an
// expression, and some numbers, such as the multiplier of a retry, must be
// integers. This is relaxed when the schema is loaded. See relaxNumbers.
package schematest

import (
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"maps"
	"sync"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"go.yaml.in/yaml/v4"
)

//go:embed testdata/workflows.json
var source []byte

var resolve = sync.OnceValues(func() (*jsonschema.Resolved, error) {
	var doc map[string]any
	if err := json.Unmarshal(source, &doc); err != nil {
		return nil, err
	}
	if err := requireMain(doc); err != nil {
		return nil, err
	}
	relaxNumbers(doc)
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return s.Resolve(nil)
})

// requireMain keeps only the form with a main subworkflow at the top level.
// The schema also accepts a bare list of steps, which Emit never writes. With
// both forms, every violation is reported only as a failed oneOf.
func requireMain(doc map[string]any) error {
	forms, _ := doc["oneOf"].([]any)
	if len(forms) != 2 {
		return fmt.Errorf("the schema has %d top-level forms, want 2", len(forms))
	}
	form, _ := forms[0].(map[string]any)
	if _, ok := form["required"]; !ok {
		return fmt.Errorf("the first top-level form does not require main")
	}
	delete(doc, "oneOf")
	maps.Copy(doc, form)
	return nil
}

// relaxNumbers lets every number in the schema also be a fraction or an
// expression.
func relaxNumbers(v any) {
	switch x := v.(type) {
	case map[string]any:
		if t := x["type"]; t == "integer" || t == "number" {
			delete(x, "type")
			x["anyOf"] = []any{
				map[string]any{"type": "number"},
				map[string]any{"type": "string", "pattern": `^\$\{.+\}$`},
			}
			return
		}
		for _, e := range x {
			relaxNumbers(e)
		}
	case []any:
		for _, e := range x {
			relaxNumbers(e)
		}
	}
}

// Check fails the test when out does not match the schema.
func Check(t testing.TB, out []byte) {
	t.Helper()
	if err := Validate(out); err != nil {
		t.Errorf("the output does not match the Workflows schema: %v\n%s", err, out)
	}
}

// Validate reports how the YAML document out differs from the schema.
func Validate(out []byte) error {
	schema, err := resolve()
	if err != nil {
		return fmt.Errorf("load the schema: %w", err)
	}
	var v any
	if err := yaml.Unmarshal(out, &v); err != nil {
		return err
	}
	return schema.Validate(v)
}
