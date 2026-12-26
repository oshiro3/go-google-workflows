package workflows_test

import (
	"errors"
	"strings"
	"testing"

	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/connectors/bigquerydatatransfer/v1"
	"github.com/oshiro3/go-google-workflows/connectors/pubsub/v1"
	"github.com/oshiro3/go-google-workflows/connectors/storagetransfer/v1"
	"github.com/oshiro3/go-google-workflows/connectors/workflowexecutions/v1"
)

func TestConnectorCall(t *testing.T) {
	res := wf.NewVar("res")
	out := emit(t, mainWith(wf.Step{Name: "publish", Do: pubsub.ProjectsTopicsPublish{
		Topic: "projects/p/topics/t",
		Body: wf.Map{"messages": wf.List{
			wf.Map{"data": "aGVsbG8=", "attributes": wf.Map{"kind": "greeting"}},
		}},
		ConnectorParams: wf.Map{"timeout": 60},
		Result:          res,
	}}), wf.YAML)
	assertContains(t, out,
		"call: googleapis.pubsub.v1.projects.topics.publish\n",
		"topic: projects/p/topics/t\n",
		"data: aGVsbG8=\n",
		"kind: greeting\n",
		"timeout: 60\n",
		"result: res\n",
	)
}

// thingCall is a connector call with a hand-written type, to test what
// the Pub/Sub definition does not have, such as enums.
type thingCall struct{ args wf.Args }

func (thingCall) StepBody() {}
func (c thingCall) CallSpec() wf.CallSpec {
	return wf.CallSpec{Kind: wf.CallConnector, Name: "googleapis.sample.v1.things.create", Args: c.args, Params: &wf.Type{
		Kind: wf.KindMap, Fields: []wf.TypeField{
			{Name: "state", Type: &wf.Type{Kind: wf.KindString, Enum: []string{"ACTIVE", "DELETED"}}},
			{Name: "score", Type: &wf.Type{Kind: wf.KindDouble}},
			{Name: "count", Type: &wf.Type{Kind: wf.KindInt}},
		},
	}}
}

func TestConnectorArgumentChecks(t *testing.T) {
	var typed struct {
		Flag wf.VarBool
		Name wf.VarString
	}
	wf.Bind(&typed)
	msg := func(m wf.Map) wf.Map { return wf.Map{"messages": wf.List{m}} }

	tests := []struct {
		name string
		call wf.Caller
		code wf.Code // empty when the call is valid
		text string  // part of the violation message
	}{
		{"valid", pubsub.ProjectsTopicsPublish{Topic: "t", Body: msg(wf.Map{"data": "x"})}, "", ""},
		{"missing argument", pubsub.ProjectsTopicsPublish{Body: msg(wf.Map{})}, wf.CodeCallArgs, `"topic"`},
		{"missing body", pubsub.ProjectsTopicsPublish{Topic: "t"}, wf.CodeCallArgs, `"body"`},
		{"missing nested field", pubsub.ProjectsTopicsPublish{Topic: "t", Body: wf.Map{}}, wf.CodeCallArgs, `"messages"`},
		{"unknown nested field", pubsub.ProjectsTopicsPublish{Topic: "t", Body: msg(wf.Map{"payload": "x"})}, wf.CodeUnknownField, "body.messages[0]"},
		{"literal of another kind", pubsub.ProjectsTopicsPublish{Topic: 1, Body: msg(wf.Map{})}, wf.CodeKindMismatch, "topic must be string"},
		{"list where an object is expected", pubsub.ProjectsTopicsPublish{Topic: "t", Body: wf.List{}}, wf.CodeKindMismatch, "body must be map"},
		{"value of a free-key map", pubsub.ProjectsTopicsPublish{Topic: "t", Body: msg(wf.Map{"attributes": wf.Map{"k": true}})}, wf.CodeKindMismatch, "attributes.k must be string"},
		{"variable of another kind", pubsub.ProjectsTopicsPublish{Topic: typed.Flag, Body: msg(wf.Map{})}, wf.CodeKindMismatch, "topic must be string, got bool"},
		{"variable of the same kind", pubsub.ProjectsTopicsPublish{Topic: typed.Name, Body: msg(wf.Map{})}, "", ""},
		{"expression is not checked", pubsub.ProjectsTopicsPublish{Topic: wf.Add("projects/", wf.NewVar("p")), Body: wf.NewVar("b")}, "", ""},
		{"connector_params", pubsub.ProjectsTopicsPublish{Topic: "t", Body: msg(wf.Map{}), ConnectorParams: wf.Map{"skip_polling": "yes"}}, wf.CodeKindMismatch, "skip_polling must be bool"},
		{"enum value", thingCall{wf.Args{"state": "ACTIVE"}}, "", ""},
		{"value outside the enum", thingCall{wf.Args{"state": "GONE"}}, wf.CodeKindMismatch, "must be one of ACTIVE, DELETED"},
		{"integer for a double", thingCall{wf.Args{"score": 1}}, "", ""},
		{"double for an integer", thingCall{wf.Args{"count": 1.5}}, wf.CodeKindMismatch, "count must be int"},
		{"null for any field", thingCall{wf.Args{"count": nil}}, "", ""},
		{"unknown argument", thingCall{wf.Args{"colour": "red"}}, wf.CodeUnknownField, `no argument "colour"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := wf.Resolve(mainWith(wf.Step{Name: "c", Do: tc.call}))
			if tc.code == "" {
				if err != nil {
					t.Fatalf("unexpected violations: %v", err)
				}
				return
			}
			vs, _ := errors.AsType[wf.Violations](err)
			if len(vs) != 1 || vs[0].Code != tc.code || !strings.Contains(vs[0].Message, tc.text) {
				t.Fatalf("want one %s violation containing %q, got %v", tc.code, tc.text, err)
			}
		})
	}
}

func TestConnectorWaits(t *testing.T) {
	ast, err := wf.Resolve(mainWith(wf.Step{Name: "c", Do: pubsub.ProjectsTopicsPublish{Topic: "t", Body: wf.NewVar("b")}}))
	if err != nil {
		t.Fatal(err)
	}
	ast.Walk(func(n wf.Node, _ []wf.Node) bool {
		if c, ok := n.(*wf.CallNode); ok && c.Waits() {
			t.Error("topics.publish does not wait for an operation")
		}
		return true
	})
}

// TestWorkflowExecutionsRun covers a method without a body whose argument and
// result take any type, and that waits for the execution to finish.
func TestWorkflowExecutionsRun(t *testing.T) {
	res := wf.NewVar("res")
	run := workflowexecutions.ProjectsLocationsWorkflowsExecutionsRun{
		WorkflowID: "child",
		Argument:   wf.Map{"items": wf.List{1, 2}},
		Result:     res,
	}
	out := emit(t, mainWith(wf.Step{Name: "run", Do: run}), wf.YAML)
	assertContains(t, out,
		"call: googleapis.workflowexecutions.v1.projects.locations.workflows.executions.run\n",
		"workflow_id: child\n",
		"items:\n",
		"result: res\n",
	)

	ast, err := wf.Resolve(mainWith(wf.Step{Name: "run", Do: run}))
	if err != nil {
		t.Fatal(err)
	}
	waits := false
	ast.Walk(func(n wf.Node, _ []wf.Node) bool {
		if c, ok := n.(*wf.CallNode); ok {
			waits = waits || c.Waits()
		}
		return true
	})
	if !waits {
		t.Error("executions.run waits for the execution")
	}

	for name, tc := range map[string]struct {
		call workflowexecutions.ProjectsLocationsWorkflowsExecutionsRun
		code wf.Code
		text string
	}{
		"missing workflow_id":      {workflowexecutions.ProjectsLocationsWorkflowsExecutionsRun{Argument: 1}, wf.CodeCallArgs, `"workflow_id"`},
		"location of another kind": {workflowexecutions.ProjectsLocationsWorkflowsExecutionsRun{WorkflowID: "w", Location: 1}, wf.CodeKindMismatch, "location must be string"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := wf.Resolve(mainWith(wf.Step{Name: "run", Do: tc.call}))
			var vs wf.Violations
			if !errors.As(err, &vs) || len(vs) != 1 || vs[0].Code != tc.code || !strings.Contains(vs[0].Message, tc.text) {
				t.Fatalf("want one %s violation containing %q, got %v", tc.code, tc.text, err)
			}
		})
	}
}

// resultCall is a connector call with a hand-written result type.
type resultCall struct{ result wf.Variable }

func (resultCall) StepBody() {}
func (c resultCall) CallSpec() wf.CallSpec {
	str := &wf.Type{Kind: wf.KindString}
	return wf.CallSpec{Kind: wf.CallConnector, Name: "googleapis.sample.v1.things.get", Result: c.result, ResultType: &wf.Type{
		Kind: wf.KindMap, Fields: []wf.TypeField{
			{Name: "name", Type: str},
			{Name: "labels", Type: &wf.Type{Kind: wf.KindMap, Elem: str}},
			{Name: "parts", Type: &wf.Type{Kind: wf.KindList, Elem: &wf.Type{Kind: wf.KindMap, Fields: []wf.TypeField{{Name: "id", Type: str}}}}},
			{Name: "extra", Type: &wf.Type{Kind: wf.KindAny}},
		},
	}}
}

func TestConnectorResultPaths(t *testing.T) {
	res, key, out := wf.NewVar("res"), wf.NewVar("key"), wf.NewVar("out")
	use := func(v any) wf.Step { return wf.Step{Name: "use", Do: wf.Assign{wf.Set(out, v)}} }
	get := wf.Step{Name: "get", Do: resultCall{result: res}}

	tests := []struct {
		name  string
		steps []wf.Step
		code  wf.Code // empty when the workflow is valid
		text  string
	}{
		{"field", []wf.Step{get, use(res.Field("name"))}, "", ""},
		{"index and field in a list", []wf.Step{get, use(res.Field("parts").Index(0).Field("id"))}, "", ""},
		{"inside an expression", []wf.Step{get, use(wf.Add(res.Field("parts").Index(wf.Sub(wf.NewVar("n"), 1)).Field("id"), "!"))}, "", ""},
		{"free-key map", []wf.Step{get, use(res.Field("labels").Field("anything"))}, "", ""},
		{"value of kind any", []wf.Step{get, use(res.Field("extra").Field("a").Index(3))}, "", ""},
		{"index that is not a literal", []wf.Step{get, use(res.Index(key))}, "", ""},
		{"unknown field", []wf.Step{get, use(res.Field("nmae"))}, wf.CodeUnknownField, `res has no field "nmae"`},
		{"unknown field in a list element", []wf.Step{get, use(res.Field("parts").Index(0).Field("ID"))}, wf.CodeUnknownField, `res.parts[0] has no field "ID"`},
		{"unknown key as an index", []wf.Step{get, use(res.Index("nmae"))}, wf.CodeUnknownField, `res has no field "nmae"`},
		{"field of a string", []wf.Step{get, use(res.Field("name").Field("first"))}, wf.CodeKindMismatch, `res.name is string and has no field "first"`},
		{"field of a list", []wf.Step{get, use(res.Field("parts").Field("id"))}, wf.CodeKindMismatch, `res.parts is list`},
		{"index of a string", []wf.Step{get, use(res.Field("name").Index(0))}, wf.CodeKindMismatch, "res.name is string and cannot be indexed"},
		{"used before the call", []wf.Step{use(res.Field("nmae")), get}, wf.CodeUnknownField, `res has no field "nmae"`},
		{"assigned elsewhere", []wf.Step{get, {Name: "set", Do: wf.Assign{wf.Set(res, wf.Map{})}}, use(res.Field("nmae"))}, "", ""},
		{"field assigned elsewhere", []wf.Step{get, {Name: "set", Do: wf.Assign{wf.Set(res.Field("nmae"), 1)}}}, "", ""},
		{"result of two calls", []wf.Step{get, {Name: "get2", Do: resultCall{result: res}}, use(res.Field("nmae"))}, "", ""},
		{"generated type", []wf.Step{
			{Name: "publish", Do: pubsub.ProjectsTopicsPublish{Topic: "t", Body: wf.NewVar("b"), Result: res}},
			use(res.Field("messageId")),
		}, wf.CodeUnknownField, `res has no field "messageId" (the result of googleapis.pubsub.v1.projects.topics.publish)`},
		{"result of kind any", []wf.Step{
			{Name: "run", Do: workflowexecutions.ProjectsLocationsWorkflowsExecutionsRun{WorkflowID: "w", Result: res}},
			use(res.Field("anything")),
		}, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := wf.Resolve(mainWith(tc.steps...))
			if tc.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var vs wf.Violations
			if !errors.As(err, &vs) || len(vs) != 1 || vs[0].Code != tc.code || !strings.Contains(vs[0].Message, tc.text) {
				t.Fatalf("want one %s violation containing %q, got %v", tc.code, tc.text, err)
			}
		})
	}
}

// TestConnectorResultPathsPerSubworkflow checks that a result type binds a
// variable only in the subworkflow that makes the call.
func TestConnectorResultPathsPerSubworkflow(t *testing.T) {
	res := wf.NewVar("res")
	other := wf.Subworkflow("other", func(self *wf.SubworkflowDef) wf.Steps {
		p := self.Param("p")
		return wf.Steps{
			{Name: "a", Do: wf.Assign{wf.Set(res, p)}},
			{Name: "b", Do: wf.Assign{wf.Set(wf.NewVar("x"), res.Field("nmae"))}},
		}
	})
	_, err := wf.Resolve(mainWith(
		wf.Step{Name: "get", Do: resultCall{result: res}},
		wf.Step{Name: "call", Do: other.Call(wf.Args{"p": res.Field("name")})},
	))
	if err != nil {
		t.Fatal(err)
	}
}

// TestTransferConnectors starts a transfer and reads its state for BigQuery
// Data Transfer and Storage Transfer, and starts a workflow without waiting.
func TestTransferConnectors(t *testing.T) {
	runs, run, op, exec := wf.NewVar("runs"), wf.NewVar("run"), wf.NewVar("op"), wf.NewVar("exec")
	out := emit(t, mainWith(
		wf.Step{Name: "startRuns", Do: bigquerydatatransfer.ProjectsLocationsTransferConfigsStartManualRuns{
			Parent: "projects/p/locations/us/transferConfigs/c",
			Body:   wf.Map{"requestedRunTime": "2026-12-01T00:00:00Z"},
			Result: runs,
		}},
		wf.Step{Name: "getRun", Do: bigquerydatatransfer.ProjectsLocationsTransferConfigsRunsGet{
			Name:   runs.Field("runs").Index(0).Field("name"),
			Result: run,
		}},
		wf.Step{Name: "runJob", Do: storagetransfer.TransferJobsRun{
			JobName: "transferJobs/j",
			Body:    wf.Map{"projectId": "p"},
			Result:  op,
		}},
		wf.Step{Name: "getOperation", Do: storagetransfer.TransferOperationsGet{Name: op.Field("name")}},
		wf.Step{Name: "create", Do: workflowexecutions.ProjectsLocationsWorkflowsExecutionsCreate{
			Parent:          "projects/p/locations/us/workflows/w",
			Body:            wf.Map{"argument": `{"n": 1}`, "callLogLevel": "LOG_ERRORS_ONLY"},
			ConnectorParams: wf.Map{"skip_polling": true},
			Result:          exec,
		}},
		wf.Step{Name: "done", Do: wf.Return{Value: wf.List{run.Field("errorStatus").Field("message"), exec.Field("state")}}},
	), wf.YAML)
	assertContains(t, out,
		"call: googleapis.bigquerydatatransfer.v1.projects.locations.transferConfigs.startManualRuns\n",
		"call: googleapis.bigquerydatatransfer.v1.projects.locations.transferConfigs.runs.get\n",
		"name: ${runs.runs[0].name}\n",
		"call: googleapis.storagetransfer.v1.transferJobs.run\n",
		"jobName: transferJobs/j\n",
		"call: googleapis.storagetransfer.v1.transferOperations.get\n",
		"call: googleapis.workflowexecutions.v1.projects.locations.workflows.executions.create\n",
		"skip_polling: true\n",
	)

	create := func(body wf.Map) wf.Caller {
		return workflowexecutions.ProjectsLocationsWorkflowsExecutionsCreate{Parent: "w", Body: body}
	}
	for name, tc := range map[string]struct {
		call wf.Caller
		code wf.Code
		text string
	}{
		"missing projectId":        {storagetransfer.TransferJobsRun{JobName: "j", Body: wf.Map{}}, wf.CodeCallArgs, `"projectId"`},
		"nested field of a range":  {bigquerydatatransfer.ProjectsLocationsTransferConfigsStartManualRuns{Parent: "c", Body: wf.Map{"requestedTimeRange": wf.Map{"start": "x"}}}, wf.CodeUnknownField, `"start"`},
		"argument is not a string": {create(wf.Map{"argument": wf.Map{"n": 1}}), wf.CodeKindMismatch, "body.argument must be string"},
		"unknown enum value":       {create(wf.Map{"callLogLevel": "ALL"}), wf.CodeKindMismatch, "LOG_ALL_CALLS"},
		"readOnly field":           {create(wf.Map{"state": "ACTIVE"}), wf.CodeUnknownField, `"state"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := wf.Resolve(mainWith(wf.Step{Name: "c", Do: tc.call}))
			vs, isVs := errors.AsType[wf.Violations](err)
			if !isVs || len(vs) != 1 || vs[0].Code != tc.code || !strings.Contains(vs[0].Message, tc.text) {
				t.Fatalf("want one %s violation containing %q, got %v", tc.code, tc.text, err)
			}
		})
	}
}
