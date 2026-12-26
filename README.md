# go-google-workflows

Define [Google Cloud Workflows](https://cloud.google.com/workflows) in Go and write them out as Workflows YAML.

- Build workflows from Go values: steps, subworkflows and expressions are ordinary Go code you can share and reuse.
- Catch mistakes before deploying: unknown jump targets, unbound variables, missing arguments, Workflows limits and more are reported together, with the location of each.
- Get the same YAML for the same definition every time.
- Write plain Workflows YAML, or a template for Terraform's `templatefile`.

## Install

```sh
go get github.com/oshiro3/go-google-workflows
```

Import the root package as `wf`:

```go
import (
	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/std"
)
```

## Example

```go
package main

import (
	"fmt"
	"log"

	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/std"
)

func main() {
	// A subworkflow with a parameter that has a default value.
	greet := wf.Subworkflow("greet", func(self *wf.SubworkflowDef) wf.Steps {
		name := self.Param("name")
		greeting := self.ParamDefault("greeting", "Hello")
		return wf.Steps{
			{Name: "build", Do: wf.Return{Value: wf.Add(greeting, ", ", name)}},
		}
	})

	main := wf.Subworkflow("main", func(self *wf.SubworkflowDef) wf.Steps {
		args := self.Param("args")
		resp, message := wf.NewVar("resp"), wf.NewVar("message")
		return wf.Steps{
			{Name: "fetch", Do: wf.Try{
				Call:  std.HTTPGet{URL: wf.Add("https://example.com/users/", args.Field("id")), Result: resp},
				Retry: &wf.Retry{Policy: std.HTTPDefaultRetry},
			}},
			{Name: "greet", Do: greet.Call(wf.Args{"name": resp.Field("body").Field("name")}).Result(message)},
			{Name: "log", Do: std.SysLog{Text: message, Severity: "INFO"}},
			{Name: "done", Do: wf.Return{Value: message}},
		}
	})

	ast, err := wf.Resolve(wf.Workflow{Main: main})
	if err != nil {
		log.Fatal(err) // every violation, with its location
	}
	out, err := wf.Emit(ast, wf.YAML)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(out))
}
```

Output:

```yaml
main:
  params: [args]
  steps:
    - fetch:
        try:
          call: http.get
          args:
            url: ${"https://example.com/users/" + args.id}
          result: resp
        retry: ${http.default_retry}
    - greet:
        call: greet
        args:
          name: ${resp.body.name}
        result: message
    - log:
        call: sys.log
        args:
          severity: INFO
          text: ${message}
    - done:
        return: ${message}
greet:
  params: [name, {greeting: Hello}]
  steps:
    - build:
        return: ${(greeting + ", ") + name}
```

## How it works

1. **Define** a workflow with Go values (`wf.Workflow`, `wf.Subworkflow`, `wf.Steps`, ...).
2. **Resolve** it with `wf.Resolve`. All problems are collected and returned as `wf.Violations`; each `wf.Violation` has a `Code`, a `Path` (subworkflow and step names) and a message. On success you get a read-only `*wf.ResolvedAST`.
3. **Emit** it with `wf.Emit` in one of the formats below.

You can also inspect the resolved workflow with `ResolvedAST.Walk`, for example to run your own checks on steps that carry `Step.Labels`.

## Syntax

Every Workflows step body has a Go counterpart.

| Workflows | Go |
|---|---|
| `assign` | `wf.Assign{wf.Set(v, value), ...}` |
| `call` (subworkflow) | `sub.Call(wf.Args{...}).Result(v)` |
| `call` (standard library) | `std.HTTPGet{...}`, `std.SysLog{...}`, `std.TextSplitCall{...}`, ... |
| `call` (`googleapis.*`) | `wf.Call{Name: "googleapis....", Args: ..., Result: v}` |
| `switch` | `wf.Switch{Conditions: []wf.Condition{{If: cond, Next: "step"}}}` |
| `next` | `Step.Next`, or a step with only `Next`. `wf.End`, `wf.Break`, `wf.Continue` |
| `for` | `wf.For("v", list, ...)`, `wf.For.Index("v", "i", list, ...)`, `wf.For.Range("v", from, to, ...)` |
| `parallel` | `wf.Parallel{Shared: wf.Vars{...}, Branches: ...}` or `wf.Parallel{For: wf.For(...)}` |
| `try` / `retry` / `except` | `wf.Try{Steps: ... or Call: ..., Retry: &wf.Retry{...}, Except: wf.Except("e", ...)}` |
| `raise` | `wf.Raise{Value: ...}` |
| `return` | `wf.Return{Value: ...}` |
| `steps` | `wf.Steps{...}` as a step body |

Comments can be attached to the workflow, subworkflows, steps, assignment rows and conditions; they are written as YAML comments.

## Variables and expressions

```go
x := wf.NewVar("x")                 // a variable named x

var vars struct {                   // or declare variables as struct fields
	Total    wf.VarInt
	LastErr  wf.VarAny `wf:"last_error"`
}
wf.Bind(&vars)                      // names them total and last_error
```

Expressions are trees built from functions; parentheses are added for you according to the Workflows operator precedence.

| Workflows | Go |
|---|---|
| `a + b`, `a - b`, `a * b`, `a / b`, `a % b`, `a // b`, `-a` | `wf.Add`, `wf.Sub`, `wf.Mul`, `wf.Div`, `wf.Mod`, `wf.FloorDiv`, `wf.Neg` |
| `==`, `!=`, `<`, `>`, `<=`, `>=`, `in` | `wf.Eq`, `wf.Ne`, `wf.Lt`, `wf.Gt`, `wf.Le`, `wf.Ge`, `wf.In` |
| `and`, `or`, `not` | `wf.And`, `wf.Or`, `wf.Not` |
| `v.field`, `v["my-key"]`, `v[0]` | `v.Field("field")`, `v.Field("my-key")`, `v.Index(0)` |
| `[1, 2]`, `{"k": "v"}` | `wf.List{1, 2}`, `wf.Map{"k": "v"}` |
| `sub(1, 2)` | `sub.Expr(1, 2)` |
| `text.split(s, "-")`, `len(s)` | `std.TextSplit(s, "-")`, `std.Len(s)` |

Go literals (`nil`, `bool`, numbers, `string`) can be used wherever a value is expected.

## Standard library

Package `std` covers the whole [Workflows standard library](https://cloud.google.com/workflows/docs/reference/stdlib/overview).

- **Call steps**: one struct per function. Blocking functions use the plain name (`std.HTTPGet`, `std.SysLog`, `std.SysSleep`, ...); the others end in `Call` (`std.TextSplitCall`, `std.SysGetEnvCall`, ...). Fields left unset are not written; a missing required argument is a violation.
- **Expressions**: one function per non-blocking function (`std.TextSplit`, `std.TimeFormat`, `std.JSONDecode`, ...) plus the expression helpers (`std.Int`, `std.String`, `std.Len`, `std.Keys`, `std.Default`, `std.If`, ...). Blocking functions cannot appear in expressions.
- **Values**: retry policies and predicates such as `std.HTTPDefaultRetry` and `std.RetryAlways`.

## Connectors

Each connector lives in `connectors/<service>/<version>` as a package named after the service. A method is a struct; `wf.Resolve` checks literal arguments against the API's request type (required fields, unknown fields, kinds and enum values).

```go
import pubsub "github.com/oshiro3/go-google-workflows/connectors/pubsub/v1"

wf.Step{Name: "publish", Do: pubsub.ProjectsTopicsPublish{
	Topic:           "projects/my-project/topics/my-topic",
	Body:            wf.Map{"messages": wf.List{wf.Map{"data": "aGVsbG8="}}},
	ConnectorParams: wf.Map{"timeout": 60},
	Result:          res,
}}
```

Only the methods defined so far have structs. To call any other method, use `wf.Call` with its `googleapis.` name; its arguments are not checked.

## Output formats

| Format | Expressions | Parameters |
|---|---|---|
| `wf.YAML` | `${...}` | not allowed |
| `wf.TerraformTemplate` | `$${...}` | `${name}` |

A parameter is a value filled in from outside the workflow, written with `wf.Param("name")`. Use `wf.TerraformTemplate` to write a template for Terraform's `templatefile`:

```go
loop := wf.For("item", wf.Param("items"), func(item wf.Var) wf.Steps { ... })
out, err := wf.Emit(ast, wf.TerraformTemplate)
```

```yaml
for:
  value: item
  in: ${items}
```

```hcl
resource "google_workflows_workflow" "example" {
  source_contents = templatefile("workflow.yaml.tftpl", { items = jsonencode(["a", "b"]) })
}
```

In this format, `${` and `%{` inside literal strings are escaped so that `templatefile` leaves them as they are.

## License

MIT. See [LICENSE](LICENSE).

The files in [testdata/reference](testdata/reference) are code samples copied from the Google Cloud Workflows documentation and are licensed under the [Apache License 2.0](testdata/reference/LICENSE-APACHE-2.0). Each file names its source page.

[internal/schematest/testdata/workflows.json](internal/schematest/testdata/workflows.json) is a copy of the Workflows schema from [SchemaStore](https://www.schemastore.org) and is licensed under the [Apache License 2.0](internal/schematest/testdata/LICENSE-APACHE-2.0). Only tests use it.
