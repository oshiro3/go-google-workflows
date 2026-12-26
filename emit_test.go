package workflows_test

import (
	"bytes"
	"testing"

	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/internal/schematest"
)

// The structure of the output is checked against the syntax reference in
// reference_test.go. The tests here cover what the reference examples do not:
// determinism, parameters, the Terraform template format and comments.

// emit resolves and emits w. YAML output is also checked against the schema.
func emit(t *testing.T, w wf.Workflow, f wf.Format) []byte {
	t.Helper()
	ast, err := wf.Resolve(w)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	out, err := wf.Emit(ast, f)
	if err != nil {
		t.Fatalf("Emit: %v", err)
	}
	if f == wf.YAML {
		schematest.Check(t, out)
	}
	return out
}

func assertContains(t *testing.T, out []byte, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestEmitIsDeterministic(t *testing.T) {
	for _, tc := range referenceCases() {
		t.Run(tc.file, func(t *testing.T) {
			first := emit(t, tc.w, wf.YAML)
			for range 10 {
				if again := emit(t, tc.w, wf.YAML); !bytes.Equal(first, again) {
					t.Fatalf("Emit is not deterministic:\n%s\n---\n%s", first, again)
				}
			}
		})
	}
}

// sumOfParam is iteration-05.yaml from the syntax reference with the list
// replaced by a parameter.
func sumOfParam() wf.Workflow {
	sum := wf.NewVar("sum")
	return mainWith(
		wf.Step{Name: "assignStep", Do: wf.Assign{wf.Set(sum, 0)}},
		wf.Step{Name: "loopStep", Do: wf.For("v", wf.Param("list"), func(v wf.Var) wf.Steps {
			return wf.Steps{{Name: "getStep", Do: wf.Assign{wf.Set(sum, wf.Add(sum, v))}}}
		})},
		wf.Step{Name: "returnStep", Do: wf.Return{Value: wf.Str("sum of ", wf.Param("name"), ": ")}},
	)
}

func TestEmitYAMLRejectsParams(t *testing.T) {
	ast, err := wf.Resolve(sumOfParam())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wf.Emit(ast, wf.YAML); err == nil {
		t.Fatal("Emit in YAML format succeeded for a workflow with parameters")
	}
}

func TestEmitTerraformTemplateParams(t *testing.T) {
	out := emit(t, sumOfParam(), wf.TerraformTemplate)
	assertContains(t, out,
		"in: ${list}\n",    // a whole-value parameter is written without quotes
		"sum: $${sum + v}", // expressions are escaped for templatefile
		"sum of ${name}: ", // a parameter inside a string
	)
}

func TestEmitTerraformTemplateEscapesLiterals(t *testing.T) {
	out := emit(t, mainWith(wf.Step{Name: "a", Do: wf.Assign{
		wf.Set(wf.NewVar("s"), "cost: ${price} %{if}"),
		wf.Set(wf.NewVar("e"), wf.Eq(wf.NewVar("s"), "${x}")),
	}}), wf.TerraformTemplate)
	assertContains(t, out, "cost: $${price} %%{if}", `$${s == "$${x}"}`)
}

func TestEmitComments(t *testing.T) {
	x := wf.NewVar("x")
	sub := wf.Subworkflow("sub", func(*wf.SubworkflowDef) wf.Steps {
		return wf.Steps{{Name: "r", Do: wf.Return{Value: 1}}}
	}).Comment("Returns one.")
	w := wf.Workflow{Comment: "Top comment.", Main: wf.Subworkflow("main", func(*wf.SubworkflowDef) wf.Steps {
		return wf.Steps{
			{Name: "init", Comment: "Step comment.", Do: wf.Assign{{Target: x, Value: 1, Comment: "Row comment."}}},
			{Name: "check", Do: wf.Switch{Conditions: []wf.Condition{{Comment: "Condition comment.", If: wf.Eq(x, 1), Next: "call"}}}},
			{Name: "call", Do: sub.Call(nil)},
		}
	})}
	out := emit(t, w, wf.YAML)
	assertContains(t, out, "# Top comment.", "# Returns one.", "# Step comment.", "# Row comment.", "# Condition comment.")
}
