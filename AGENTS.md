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

### Generated code

`std` and `connectors` are generated from hand-maintained definitions. The procedures are skills in `.claude/skills`:

- [update-stdlib](.claude/skills/update-stdlib/SKILL.md): update `std` to the latest standard library reference
- [add-connector](.claude/skills/add-connector/SKILL.md): add a connector method, service or version

Do not edit `*_gen.go` by hand. Commit the generated files; tests fail when they do not match their definitions.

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
