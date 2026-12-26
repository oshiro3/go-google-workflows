package workflows_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/connectors/pubsub/v1"
	"github.com/oshiro3/go-google-workflows/std"
)

func mainWith(steps ...wf.Step) wf.Workflow {
	return wf.Workflow{Main: wf.Subworkflow("main", func(*wf.SubworkflowDef) wf.Steps { return steps })}
}

func ok(name string) wf.Step {
	return wf.Step{Name: name, Do: wf.Assign{wf.Set(wf.NewVar("x"), 1)}}
}

type unknownBody struct{}

func (unknownBody) StepBody() {}

type oddCaller struct{}

func (oddCaller) StepBody()             {}
func (oddCaller) CallSpec() wf.CallSpec { return wf.CallSpec{Kind: 99, Name: "x"} }

func nestedParallel(depth int) wf.Steps {
	if depth == 0 {
		return wf.Steps{ok("leaf")}
	}
	inner := nestedParallel(depth - 1)
	return wf.Steps{{Name: "p" + strings.Repeat("x", depth), Do: wf.Parallel{Branches: []wf.Branch{
		{Name: "a", Steps: inner},
		{Name: "b", Steps: wf.Steps{ok("b" + strings.Repeat("x", depth))}},
	}}}}
}

func TestResolveViolations(t *testing.T) {
	x := wf.NewVar("x")
	var typed struct{ Flag wf.VarBool }
	wf.Bind(&typed)
	long := wf.Add(x, 1)
	for range 100 {
		long = wf.Add(long, 1)
	}

	tests := []struct {
		code wf.Code
		w    wf.Workflow
		path string
	}{
		{wf.CodeNoMain, wf.Workflow{}, ""},
		{wf.CodeEmptyName, mainWith(wf.Step{Do: wf.Assign{wf.Set(x, 1)}}), "main/"},
		{wf.CodeDuplicateStep, mainWith(ok("a"), ok("a")), "main/a"},
		{wf.CodeReservedStepName, mainWith(wf.Step{Name: "loop", Do: wf.For("i", wf.List{1}, func(wf.Var) wf.Steps {
			return wf.Steps{ok("break")}
		})}), "main/loop/break"},
		{wf.CodeDuplicateParam, wf.Workflow{Main: wf.Subworkflow("main", func(s *wf.SubworkflowDef) wf.Steps {
			s.Param("a")
			s.Param("a")
			return wf.Steps{ok("a")}
		})}, "main"},
		{wf.CodeInvalidDefault, wf.Workflow{Main: wf.Subworkflow("main", func(s *wf.SubworkflowDef) wf.Steps {
			s.ParamDefault("a", wf.Add(x, 1))
			return wf.Steps{ok("a")}
		})}, "main"},
		{wf.CodeSubworkflowConflict, func() wf.Workflow {
			a := wf.Subworkflow("sub", func(*wf.SubworkflowDef) wf.Steps { return wf.Steps{ok("a")} })
			b := wf.Subworkflow("sub", func(*wf.SubworkflowDef) wf.Steps { return wf.Steps{ok("b")} })
			return mainWith(wf.Step{Name: "ca", Do: a.Call(nil)}, wf.Step{Name: "cb", Do: b.Call(nil)})
		}(), "sub"},
		{wf.CodeUnknownJump, mainWith(wf.Step{Name: "a", Do: wf.Jump{To: "nowhere"}}), "main/a"},
		{wf.CodeJumpAcrossBoundary, mainWith(
			ok("out"),
			wf.Step{Name: "loop", Do: wf.For("i", wf.List{1}, func(wf.Var) wf.Steps {
				return wf.Steps{{Name: "j", Do: wf.Jump{To: "out"}}}
			})},
		), "main/loop/j"},
		{wf.CodeBreakOutsideFor, mainWith(wf.Step{Name: "a", Do: wf.Jump{To: wf.Break}}), "main/a"},
		{wf.CodeNextNotAllowed, mainWith(wf.Step{Name: "a", Do: wf.Return{}, Next: wf.End}), "main/a"},
		{wf.CodeNoBody, mainWith(wf.Step{Name: "a"}), "main/a"},
		{wf.CodeUnknownBody, mainWith(wf.Step{Name: "a", Do: unknownBody{}}), "main/a"},
		{wf.CodeUnboundVar, mainWith(wf.Step{Name: "a", Do: wf.Return{Value: wf.Var{}}}), "main/a"},
		{wf.CodeInvalidValue, mainWith(wf.Step{Name: "a", Do: wf.Return{Value: struct{}{}}}), "main/a"},
		{wf.CodeInvalidStr, mainWith(wf.Step{Name: "a", Do: wf.Return{Value: wf.Str("n=", 1)}}), "main/a"},
		{wf.CodeInvalidTarget, mainWith(wf.Step{Name: "a", Do: wf.Assign{wf.Set(wf.Param("p"), 1)}}), "main/a"},
		{wf.CodeKindMismatch, mainWith(wf.Step{Name: "a", Do: wf.Assign{wf.Set(typed.Flag, "yes")}}), "main/a"},
		{wf.CodeAssignCount, mainWith(wf.Step{Name: "a", Do: wf.Assign{}}), "main/a"},
		{wf.CodeSwitchCount, mainWith(wf.Step{Name: "a", Do: wf.Switch{}}), "main/a"},
		{wf.CodeConditionBody, mainWith(wf.Step{Name: "a", Do: wf.Switch{Conditions: []wf.Condition{
			{If: true, Next: wf.End, Return: &wf.Return{}},
		}}}), "main/a/condition[0]"},
		{wf.CodeExprTooLong, mainWith(wf.Step{Name: "a", Do: wf.Return{Value: long}}), "main/a"},
		{wf.CodeTryDirectFor, mainWith(wf.Step{Name: "a", Do: wf.Try{Steps: wf.Steps{
			{Name: "loop", Do: wf.For("i", wf.List{1}, func(wf.Var) wf.Steps { return wf.Steps{ok("b")} })},
		}}}), "main/a/loop"},
		{wf.CodeTryBody, mainWith(wf.Step{Name: "a", Do: wf.Try{
			Steps: wf.Steps{ok("b")},
			Call:  wf.Call{Name: "googleapis.x.v1.get"},
		}}), "main/a"},
		{wf.CodeRetryPolicy, mainWith(wf.Step{Name: "a", Do: wf.Try{
			Steps: wf.Steps{ok("b")},
			Retry: &wf.Retry{Policy: wf.RawExpr("http.default_retry"), MaxRetries: 3},
		}}), "main/a"},
		{wf.CodeParallelBody, mainWith(wf.Step{Name: "a", Do: wf.Parallel{}}), "main/a"},
		{wf.CodeParallelBranchCount, mainWith(wf.Step{Name: "a", Do: wf.Parallel{Branches: []wf.Branch{
			{Name: "only", Steps: wf.Steps{ok("b")}},
		}}}), "main/a"},
		{wf.CodeParallelDepth, mainWith(nestedParallel(3)...), "main/pxxx/pxx/px"},
		{wf.CodeParallelReturn, mainWith(wf.Step{Name: "a", Do: wf.Parallel{Branches: []wf.Branch{
			{Name: "b1", Steps: wf.Steps{{Name: "r", Do: wf.Return{}}}},
			{Name: "b2", Steps: wf.Steps{ok("b")}},
		}}}), "main/a/r"},
		{wf.CodeParallelNotShared, mainWith(
			ok("init"),
			wf.Step{Name: "a", Do: wf.Parallel{Branches: []wf.Branch{
				{Name: "b1", Steps: wf.Steps{{Name: "set", Do: wf.Assign{wf.Set(x, 2)}}}},
				{Name: "b2", Steps: wf.Steps{ok("b")}},
			}}},
		), "main/a/set"},
		{wf.CodeSubworkflowArgs, func() wf.Workflow {
			sub := wf.Subworkflow("sub", func(s *wf.SubworkflowDef) wf.Steps {
				s.Param("n")
				return wf.Steps{ok("a")}
			})
			return mainWith(wf.Step{Name: "c", Do: sub.Call(wf.Args{"m": 1})})
		}(), "main/c"},
		{wf.CodeRawCallName, mainWith(wf.Step{Name: "a", Do: wf.Call{Name: "http.get"}}), "main/a"},
		{wf.CodeCallArgs, mainWith(wf.Step{Name: "a", Do: std.HTTPGet{}}), "main/a"},
		{wf.CodeUnknownField, mainWith(wf.Step{Name: "a", Do: pubsub.ProjectsTopicsPublish{Topic: "t", Body: wf.Map{"messages": wf.List{}}, Result: nil, ConnectorParams: wf.Map{"retries": 3}}}), "main/a"},
		{wf.CodeBlockingInExpr, mainWith(wf.Step{Name: "a", Do: wf.Return{Value: wf.Func("http.get", "u")}}), "main/a"},
		{wf.CodeUnsupportedCallKind, mainWith(wf.Step{Name: "a", Do: oddCaller{}}), "main/a"},
	}

	tested := map[wf.Code]bool{}
	for _, tc := range tests {
		tested[tc.code] = true
		t.Run(string(tc.code), func(t *testing.T) {
			ast, err := wf.Resolve(tc.w)
			if ast != nil {
				t.Error("Resolve returned a ResolvedAST together with violations")
			}
			vs, isVs := errors.AsType[wf.Violations](err)
			if !isVs {
				t.Fatalf("Resolve error = %v, want Violations", err)
			}
			i := slices.IndexFunc(vs, func(v wf.Violation) bool { return v.Code == tc.code })
			if i < 0 {
				t.Fatalf("no violation %s in:\n%v", tc.code, vs)
			}
			if got := strings.Join(vs[i].Path, "/"); got != tc.path {
				t.Errorf("path = %q, want %q", got, tc.path)
			}
		})
	}
	for _, c := range wf.AllCodes {
		if !tested[c] {
			t.Errorf("code %s has no test", c)
		}
	}
}

func TestResolveDefaultMakesArgumentOptional(t *testing.T) {
	sub := wf.Subworkflow("sub", func(s *wf.SubworkflowDef) wf.Steps {
		s.Param("n")
		s.ParamDefault("m", wf.List{1, wf.Map{"k": "v"}})
		return wf.Steps{ok("a")}
	})
	if _, err := wf.Resolve(mainWith(wf.Step{Name: "c", Do: sub.Call(wf.Args{"n": 1})})); err != nil {
		t.Fatalf("an argument with a default was required: %v", err)
	}
	_, err := wf.Resolve(mainWith(wf.Step{Name: "c", Do: sub.Call(wf.Args{"m": 1})}))
	if vs, _ := errors.AsType[wf.Violations](err); len(vs) != 1 || vs[0].Code != wf.CodeSubworkflowArgs {
		t.Fatalf("an argument without a default was optional: %v", err)
	}
}

func TestResolveSubworkflowInExpression(t *testing.T) {
	sub := wf.Subworkflow("sub", func(s *wf.SubworkflowDef) wf.Steps {
		s.Param("a")
		s.ParamDefault("b", 1)
		return wf.Steps{ok("x")}
	})
	tests := []struct {
		args []any
		ok   bool
	}{
		{[]any{}, false},
		{[]any{1}, true},
		{[]any{1, 2}, true},
		{[]any{1, 2, 3}, false},
	}
	for _, tc := range tests {
		ast, err := wf.Resolve(mainWith(wf.Step{Name: "c", Do: wf.Return{Value: sub.Expr(tc.args...)}}))
		if tc.ok != (err == nil) {
			t.Errorf("%d arguments: err = %v, want ok = %v", len(tc.args), err, tc.ok)
			continue
		}
		if tc.ok && len(ast.Subworkflows()) != 2 {
			t.Errorf("%d arguments: the subworkflow called in an expression is not in the output", len(tc.args))
		}
	}
}

func TestResolveCollectsAllViolations(t *testing.T) {
	_, err := wf.Resolve(mainWith(wf.Step{Name: "a"}, wf.Step{Name: "b", Do: wf.Jump{To: "nowhere"}}))
	vs, _ := errors.AsType[wf.Violations](err)
	if len(vs) != 2 {
		t.Fatalf("got %d violations, want 2:\n%v", len(vs), vs)
	}
}

func TestResolveDeduplicatesSameSubworkflow(t *testing.T) {
	mk := func() *wf.SubworkflowDef {
		return wf.Subworkflow("sub", func(*wf.SubworkflowDef) wf.Steps { return wf.Steps{ok("a")} })
	}
	ast, err := wf.Resolve(mainWith(wf.Step{Name: "c1", Do: mk().Call(nil)}, wf.Step{Name: "c2", Do: mk().Call(nil)}))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(ast.Subworkflows()); n != 2 {
		t.Fatalf("got %d subworkflows, want 2 (main and sub)", n)
	}
}

func TestWalkVisitsLabels(t *testing.T) {
	ast, err := wf.Resolve(mainWith(
		wf.Step{Name: "a", Labels: []string{"notify"}, Do: wf.Steps{{Name: "b", Labels: []string{"inner"}, Do: wf.Jump{To: wf.End}}}},
	))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	ast.Walk(func(n wf.Node, anc []wf.Node) bool {
		if s, ok := n.(*wf.StepNode); ok {
			got = append(got, s.Name()+":"+strings.Join(s.Labels(), ",")+":"+string(rune('0'+len(anc))))
		}
		return true
	})
	want := []string{"a:notify:1", "b:inner:3"}
	if !slices.Equal(got, want) {
		t.Errorf("Walk = %v, want %v", got, want)
	}
}

func TestBindNames(t *testing.T) {
	var v struct {
		AllSucceeded wf.VarBool
		Custom       wf.VarString `wf:"my_name"`
		Plain        wf.Var
		ignored      wf.VarInt
		Other        int
	}
	wf.Bind(&v)
	if v.AllSucceeded.Name() != "allSucceeded" || v.AllSucceeded.Kind() != wf.KindBool {
		t.Errorf("AllSucceeded = %q %v", v.AllSucceeded.Name(), v.AllSucceeded.Kind())
	}
	if v.Custom.Name() != "my_name" {
		t.Errorf("Custom = %q", v.Custom.Name())
	}
	if v.Plain.Name() != "plain" {
		t.Errorf("Plain = %q", v.Plain.Name())
	}
	if v.ignored.Bound() {
		t.Error("unexported field was bound")
	}
}

// TestResolveReservedStepNames checks that break and continue are reserved
// anywhere inside a for loop, and only there.
func TestResolveReservedStepNames(t *testing.T) {
	loop := func(s wf.Step) wf.Workflow {
		return mainWith(wf.Step{Name: "loop", Do: wf.For("i", wf.List{1}, func(wf.Var) wf.Steps { return wf.Steps{s} })})
	}
	tests := []struct {
		name     string
		w        wf.Workflow
		reserved bool
	}{
		{"break in a loop", loop(ok("break")), true},
		{"continue in a loop", loop(ok("continue")), true},
		{"nested steps in a loop", loop(wf.Step{Name: "group", Do: wf.Steps{ok("continue")}}), true},
		{"outside a loop", mainWith(ok("break"), ok("continue")), false},
		{"another name in a loop", loop(ok("a")), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := wf.Resolve(tc.w)
			if !tc.reserved {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			vs, isVs := errors.AsType[wf.Violations](err)
			if !isVs || len(vs) != 1 || vs[0].Code != wf.CodeReservedStepName {
				t.Fatalf("want one %s violation, got %v", wf.CodeReservedStepName, err)
			}
		})
	}
}

// TestLoopVariableKinds checks that only the index of a for loop has a kind.
func TestLoopVariableKinds(t *testing.T) {
	var got []wf.Kind
	record := func(vs ...wf.Var) wf.Steps {
		for _, v := range vs {
			got = append(got, v.Kind())
		}
		return wf.Steps{ok("a")}
	}
	wf.For("v", wf.List{1}, func(v wf.Var) wf.Steps { return record(v) })
	wf.For.Index("v", "i", wf.List{1}, func(v, i wf.Var) wf.Steps { return record(v, i) })
	wf.For.Range("v", 1, 2, func(v wf.Var) wf.Steps { return record(v) })
	wf.Except("e", func(e wf.Var) wf.Steps { return record(e) })
	if want := []wf.Kind{wf.KindAny, wf.KindAny, wf.KindInt, wf.KindAny, wf.KindAny}; !slices.Equal(got, want) {
		t.Errorf("kinds = %v, want %v", got, want)
	}

	_, err := wf.Resolve(mainWith(wf.Step{Name: "loop", Do: wf.For.Index("v", "i", wf.List{1}, func(_, i wf.Var) wf.Steps {
		return wf.Steps{{Name: "publish", Do: pubsub.ProjectsTopicsPublish{Topic: i, Body: wf.NewVar("b")}}}
	})}))
	vs, isVs := errors.AsType[wf.Violations](err)
	if !isVs || len(vs) != 1 || vs[0].Code != wf.CodeKindMismatch {
		t.Fatalf("want one %s violation, got %v", wf.CodeKindMismatch, err)
	}
}
