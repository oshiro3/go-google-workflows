package workflows_test

import (
	"reflect"
	"testing"

	"go.yaml.in/yaml/v4"

	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/std"
)

// These tests cover the syntax that the reference examples in
// reference_test.go do not use. Each case gives the expected YAML; the
// comparison ignores formatting in the same way as the reference tests.

func TestFeatures(t *testing.T) {
	tests := []struct {
		name string
		w    wf.Workflow
		want string
	}{
		{
			name: "continue and break in a for loop",
			w: mainWith(
				wf.Step{Name: "init", Do: wf.Assign{wf.Set(wf.NewVar("odd"), wf.List{})}},
				wf.Step{Name: "loop", Do: wf.For.Range("n", 1, 10, func(n wf.Var) wf.Steps {
					odd := wf.NewVar("odd")
					return wf.Steps{
						{Name: "stopAt7", Do: wf.Switch{Conditions: []wf.Condition{{If: wf.Eq(n, 7), Next: wf.Break}}}},
						{Name: "skipEven", Do: wf.Switch{Conditions: []wf.Condition{{If: wf.Eq(wf.Mod(n, 2), 0), Next: wf.Continue}}}},
						{Name: "add", Do: wf.Assign{wf.Set(odd, std.ListConcat(odd, n))}},
					}
				})},
				wf.Step{Name: "done", Do: wf.Return{Value: wf.NewVar("odd")}},
			),
			want: `
main:
  steps:
    - init:
        assign:
          - odd: []
    - loop:
        for:
          value: n
          range: [1, 10]
          steps:
            - stopAt7:
                switch:
                  - condition: ${n == 7}
                    next: break
            - skipEven:
                switch:
                  - condition: ${n % 2 == 0}
                    next: continue
            - add:
                assign:
                  - odd: ${list.concat(odd, n)}
    - done:
        return: ${odd}
`,
		},
		{
			name: "for loop with index over a list",
			w: mainWith(
				wf.Step{Name: "init", Do: wf.Assign{wf.Set(wf.NewVar("total"), 0)}},
				wf.Step{Name: "loop", Do: wf.For.Index("item", "i", wf.List{"a", "b"}, func(item, i wf.Var) wf.Steps {
					total := wf.NewVar("total")
					return wf.Steps{{Name: "add", Do: wf.Assign{wf.Set(total, wf.Add(total, i))}}}
				})},
			),
			want: `
main:
  steps:
    - init:
        assign:
          - total: 0
    - loop:
        for:
          value: item
          index: i
          in: ["a", "b"]
          steps:
            - add:
                assign:
                  - total: ${total + i}
`,
		},
		{
			name: "recursive subworkflow",
			w: func() wf.Workflow {
				factorial := wf.Subworkflow("factorial", func(self *wf.SubworkflowDef) wf.Steps {
					n := self.Param("n")
					r := wf.NewVar("r")
					return wf.Steps{
						{Name: "base", Do: wf.Switch{Conditions: []wf.Condition{{If: wf.Le(n, 1), Return: &wf.Return{Value: 1}}}}},
						{Name: "recurse", Do: self.Call(wf.Args{"n": wf.Sub(n, 1)}).Result(r)},
						{Name: "multiply", Do: wf.Return{Value: wf.Mul(n, r)}},
					}
				})
				return wf.Workflow{Main: wf.Subworkflow("main", func(*wf.SubworkflowDef) wf.Steps {
					res := wf.NewVar("res")
					return wf.Steps{
						{Name: "call", Do: factorial.Call(wf.Args{"n": 5}).Result(res)},
						{Name: "done", Do: wf.Return{Value: res}},
					}
				})}
			}(),
			want: `
main:
  steps:
    - call:
        call: factorial
        args:
          n: 5
        result: res
    - done:
        return: ${res}
factorial:
  params: [n]
  steps:
    - base:
        switch:
          - condition: ${n <= 1}
            return: 1
    - recurse:
        call: factorial
        args:
          n: ${n - 1}
        result: r
    - multiply:
        return: ${n * r}
`,
		},
		{
			name: "subworkflow called recursively in an expression",
			w: func() wf.Workflow {
				sum := wf.Subworkflow("sum_to", func(self *wf.SubworkflowDef) wf.Steps {
					n := self.Param("n")
					return wf.Steps{
						{Name: "base", Do: wf.Switch{Conditions: []wf.Condition{{If: wf.Eq(n, 0), Return: &wf.Return{Value: 0}}}}},
						{Name: "recurse", Do: wf.Return{Value: wf.Add(n, self.Expr(wf.Sub(n, 1)))}},
					}
				})
				return wf.Workflow{Main: wf.Subworkflow("main", func(*wf.SubworkflowDef) wf.Steps {
					return wf.Steps{{Name: "done", Do: wf.Return{Value: sum.Expr(3)}}}
				})}
			}(),
			want: `
main:
  steps:
    - done:
        return: ${sum_to(3)}
sum_to:
  params: [n]
  steps:
    - base:
        switch:
          - condition: ${n == 0}
            return: 0
    - recurse:
        return: ${n + sum_to(n - 1)}
`,
		},
		{
			name: "return without a value, nested steps and a step with only next",
			w: mainWith(
				wf.Step{Name: "group", Do: wf.Steps{
					{Name: "first", Do: wf.Assign{wf.Set(wf.NewVar("x"), 1)}},
					{Name: "second", Do: wf.Assign{wf.Set(wf.NewVar("y"), 2)}},
				}},
				wf.Step{Name: "skip", Next: "finish"},
				wf.Step{Name: "unreachable", Do: wf.Raise{Value: "not reached"}},
				wf.Step{Name: "finish", Do: wf.Return{}},
			),
			want: `
main:
  steps:
    - group:
        steps:
          - first:
              assign:
                - x: 1
          - second:
              assign:
                - y: 2
    - skip:
        next: finish
    - unreachable:
        raise: "not reached"
    - finish:
        return: null
`,
		},
		{
			name: "except body and variables declared with Bind",
			w: func() wf.Workflow {
				var v struct {
					Attempts wf.VarInt
					LastErr  wf.VarAny `wf:"last_error"`
				}
				wf.Bind(&v)
				return mainWith(
					wf.Step{Name: "init", Do: wf.Assign{wf.Set(v.Attempts, 0), wf.Set(v.LastErr, nil)}},
					wf.Step{Name: "divide", Do: wf.Try{
						Steps: wf.Steps{{Name: "compute", Do: wf.Assign{wf.Set(wf.NewVar("q"), wf.Div(1, 0))}}},
						Except: wf.Except("e", func(e wf.Var) wf.Steps {
							return wf.Steps{
								{Name: "record", Do: wf.Assign{
									wf.Set(v.Attempts, wf.Add(v.Attempts, 1)),
									wf.Set(v.LastErr, e.Field("message")),
								}},
							}
						}),
					}},
					wf.Step{Name: "done", Do: wf.Return{Value: v.LastErr}},
				)
			}(),
			want: `
main:
  steps:
    - init:
        assign:
          - attempts: 0
          - last_error: null
    - divide:
        try:
          steps:
            - compute:
                assign:
                  - q: ${1 / 0}
        except:
          as: e
          steps:
            - record:
                assign:
                  - attempts: ${attempts + 1}
                  - last_error: ${e.message}
    - done:
        return: ${last_error}
`,
		},
		{
			name: "parallel branches with exception_policy",
			w: mainWith(
				wf.Step{Name: "init", Do: wf.Assign{wf.Set(wf.NewVar("a"), 0), wf.Set(wf.NewVar("b"), 0)}},
				wf.Step{Name: "both", Do: wf.Parallel{
					ExceptionPolicy: "continueAll",
					Shared:          wf.Vars{wf.NewVar("a"), wf.NewVar("b")},
					Branches: []wf.Branch{
						{Name: "left", Steps: wf.Steps{{Name: "setA", Do: wf.Assign{wf.Set(wf.NewVar("a"), 1)}}}},
						{Name: "right", Steps: wf.Steps{{Name: "setB", Do: wf.Assign{wf.Set(wf.NewVar("b"), 2)}}}},
					},
				}},
				wf.Step{Name: "done", Do: wf.Return{Value: wf.Add(wf.NewVar("a"), wf.NewVar("b"))}},
			),
			want: `
main:
  steps:
    - init:
        assign:
          - a: 0
          - b: 0
    - both:
        parallel:
          exception_policy: continueAll
          shared: [a, b]
          branches:
            - left:
                steps:
                  - setA:
                      assign:
                        - a: 1
            - right:
                steps:
                  - setB:
                      assign:
                        - b: 2
    - done:
        return: ${a + b}
`,
		},
		{
			name: "retry with a policy value and a raise of a map",
			w: mainWith(
				wf.Step{Name: "fetch", Do: wf.Try{
					Call:  std.HTTPGet{URL: "https://example.com/status", Result: wf.NewVar("resp")},
					Retry: &wf.Retry{Policy: std.HTTPDefaultRetry},
				}},
				wf.Step{Name: "check", Do: wf.Switch{Conditions: []wf.Condition{{
					If:    wf.Ne(wf.NewVar("resp").Field("code"), 200),
					Raise: &wf.Raise{Value: wf.Map{"code": wf.NewVar("resp").Field("code"), "message": "unexpected status"}},
				}}}},
			),
			want: `
main:
  steps:
    - fetch:
        try:
          call: http.get
          args:
            url: https://example.com/status
          result: resp
        retry: ${http.default_retry}
    - check:
        switch:
          - condition: ${resp.code != 200}
            raise:
              code: ${resp.code}
              message: unexpected status
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := emit(t, tc.w, wf.YAML)
			var got, want any
			if err := yaml.Unmarshal(out, &got); err != nil {
				t.Fatalf("output is not YAML: %v\n%s", err, out)
			}
			if err := yaml.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatalf("expected YAML is broken: %v", err)
			}
			if !reflect.DeepEqual(normalize(got), normalize(want)) {
				t.Errorf("output differs\n--- got\n%s\n--- want\n%s", out, tc.want)
			}
		})
	}
}

// TestRangeWithExpressions checks that expressions in a range are quoted.
// [${x}, ${y}] without quotes is not valid YAML; see "Multiple expressions in a
// list" in https://docs.cloud.google.com/workflows/docs/troubleshooting.
func TestRangeWithExpressions(t *testing.T) {
	x, y := wf.NewVar("x"), wf.NewVar("y")
	for _, tc := range []struct {
		from, to any
		want     string
	}{
		{1, 9, "range: [1, 9]\n"},
		{x, y, "range: ['${x}', '${y}']\n"},
		{1, wf.Add(y, 1), "range: [1, '${y + 1}']\n"},
	} {
		out := emit(t, mainWith(wf.Step{Name: "loop", Do: wf.For.Range("v", tc.from, tc.to, func(wf.Var) wf.Steps {
			return wf.Steps{{Name: "a", Do: wf.Jump{To: wf.Continue}}}
		})}), wf.YAML)
		assertContains(t, out, tc.want)
	}
}
