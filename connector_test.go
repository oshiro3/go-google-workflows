package workflows_test

import (
	"errors"
	"strings"
	"testing"

	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/connectors/pubsub/v1"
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
