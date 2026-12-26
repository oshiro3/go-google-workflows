# Agents

## development
### Module and packages

- The module path is `github.com/oshiro3/go-google-workflows`. `go.mod` is at the repository root.
- Import the root package (`workflows`) with the alias `wf`: `import wf "github.com/oshiro3/go-google-workflows"`. Code and documents use this alias.
- The packages are:

| Package | Contents |
|---|---|
| `workflows` (module root) | Syntax definitions, values, variables, expressions, resolution, ResolvedAST, output |
| `std` | Standard library functions, generated from `std/stdlib.json` |
| `connectors/<service>/<version>` | One struct per connector method, generated from CUE |

The location and usage of the connector CUE files and their generator are described in [doc/design/connector/design.md](doc/design/connector/design.md).

The testing policy is in [doc/testing.md](doc/testing.md).

### Updating the standard library

1. A person checks the official standard library reference and edits `std/stdlib.json`. For each function, write its name, whether it blocks, whether it is a name used as a value, and its argument names and whether each is optional. Write the date of the check in `checked`. Do not copy descriptions from the reference: its text is CC BY 4.0, and copying it requires attribution.
2. Run `go generate` in `std`. `tools/stdgen` rewrites `calls_gen.go`, `functions_gen.go` and `values_gen.go`.
3. Commit the generated files too. The `tools/stdgen` test fails when they do not match `stdlib.json`.

`tools/stdgen` does not read the web. Reflecting the reference in `stdlib.json` is a person's responsibility. The built-in expression functions (`std/helpers.go`) are few, so they are written by hand.

### Commit messages

These are recommendations and are not enforced.

```
<area>: <the problem solved, or the purpose of the change>

<body, optional>
```

- The area is `workflows` (the root package), `std`, `connectors/<service>`, `connectorgen`, `stdgen` or `doc`. Use `all` when no single area fits.
- The diff already shows what changed, so make the problem or purpose clear instead. When the purpose is the change itself, such as adding a method, just write the change.
- Put background that does not fit in the first line in the body.
- For a change that breaks compatibility, write in the body how users fix their code.

| Only what changed | Problem or purpose |
|---|---|
| `workflows: add resulttype.go` | `workflows: catch misspelled fields of connector results` |
| `connectorgen: change goField` | `connectorgen: follow Go naming for ID fields` |
| `connectorgen: generate one file per CUE file` | `connectorgen: keep generated files small as methods grow` |
| `doc: edit todo.md` | `doc: drop open questions settled by the implementation` |
