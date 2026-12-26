package std_test

import (
	"bytes"
	"errors"
	"testing"

	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/internal/schematest"
	"github.com/oshiro3/go-google-workflows/std"
)

func emitMain(t *testing.T, steps ...wf.Step) ([]byte, error) {
	t.Helper()
	ast, err := wf.Resolve(wf.Workflow{Main: wf.Subworkflow("main", func(*wf.SubworkflowDef) wf.Steps { return steps })})
	if err != nil {
		return nil, err
	}
	out, err := wf.Emit(ast, wf.YAML)
	if err == nil {
		schematest.Check(t, out)
	}
	return out, err
}

func TestExpressionFunctions(t *testing.T) {
	s := wf.NewVar("s")
	tests := []struct {
		x    wf.Expr
		want string
	}{
		{std.TextSplit(s, "-"), `text.split(s, "-")`},
		{std.TimeFormat(std.SysNow()), `time.format(sys.now())`},
		{std.TimeFormat(1, "Asia/Tokyo"), `time.format(1, "Asia/Tokyo")`},
		{std.EventsCreateCallbackEndpoint("POST"), `events.create_callback_endpoint("POST")`},
		{std.ExecutionsExecutionError(s), `experimental.executions.execution_error(s)`},
		{std.Default(std.MapGet(s, "k"), ""), `default(map.get(s, "k"), "")`},
		{std.If(wf.Gt(std.Len(s), 0), std.Int("1"), 0), `if(len(s) > 0, int("1"), 0)`},
	}
	for _, tc := range tests {
		out, err := emitMain(t, wf.Step{Name: "r", Do: wf.Return{Value: tc.x}})
		if err != nil {
			t.Fatalf("%s: %v", tc.want, err)
		}
		if !bytes.Contains(out, []byte("${"+tc.want+"}")) {
			t.Errorf("output does not contain ${%s}:\n%s", tc.want, out)
		}
	}
}

func TestCallStructs(t *testing.T) {
	res := wf.NewVar("res")
	out, err := emitMain(t,
		wf.Step{Name: "get", Do: std.HTTPGet{URL: "https://example.com", Timeout: 30, Result: res}},
		wf.Step{Name: "log", Do: std.SysLog{Text: res, Severity: "INFO"}},
		wf.Step{Name: "env", Do: std.SysGetEnvCall{Name: "GOOGLE_CLOUD_PROJECT_ID", Result: res}},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"call: http.get\n", "url: https://example.com\n", "timeout: 30\n", "result: res\n",
		"call: sys.log\n", "severity: INFO\n", "text: ${res}\n",
		"call: sys.get_env\n", "name: GOOGLE_CLOUD_PROJECT_ID\n",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	// A field left nil is not written.
	if bytes.Contains(out, []byte("headers")) {
		t.Errorf("an unset argument was written:\n%s", out)
	}
}

func TestCallStructRequiredArguments(t *testing.T) {
	_, err := emitMain(t, wf.Step{Name: "get", Do: std.HTTPRequest{URL: "https://example.com"}})
	vs, _ := errors.AsType[wf.Violations](err)
	if len(vs) != 1 || vs[0].Code != wf.CodeCallArgs {
		t.Fatalf("want one call-args violation for the missing method, got %v", err)
	}
}

func TestValues(t *testing.T) {
	out, err := emitMain(t, wf.Step{Name: "t", Do: wf.Try{
		Call:  std.HTTPGet{URL: "https://example.com"},
		Retry: &wf.Retry{Policy: std.HTTPDefaultRetry},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("retry: ${http.default_retry}\n")) {
		t.Errorf("output:\n%s", out)
	}
}

func TestTooManyOptionalArguments(t *testing.T) {
	_, err := emitMain(t, wf.Step{Name: "r", Do: wf.Return{Value: std.TimeFormat(1, "UTC", "extra")}})
	vs, _ := errors.AsType[wf.Violations](err)
	if len(vs) != 1 || vs[0].Code != wf.CodeCallArgs {
		t.Fatalf("want one call-args violation for the extra argument, got %v", err)
	}
}

func TestTypedResultVariable(t *testing.T) {
	var v struct{ Body wf.VarString }
	wf.Bind(&v)
	out, err := emitMain(t, wf.Step{Name: "get", Do: std.HTTPGet{URL: "https://example.com", Result: v.Body}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("result: body\n")) {
		t.Errorf("output:\n%s", out)
	}
}
