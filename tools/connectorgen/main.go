// Command connectorgen writes the Go code of a connector package from its CUE definitions.
//
// Usage:
//
//	connectorgen DIR
//
// DIR is connectors/<service>/<version>. Its CUE files form one CUE package
// named after the service. Each value of the methods field must match #Method
// in schema.cue, and its call must start with googleapis.<service>.<version>.
// A method belongs in the file named after its resource: the method
// projects.topics.publish belongs in topics.cue.
//
// For each CUE file x.cue, connectorgen writes x_gen.go with the methods and
// definitions written in that file. It writes nothing for a file that has
// neither, and removes *_gen.go files that no CUE file produces.
// Each connectors/<service>/<version>/doc.go runs it with go generate.
package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"go/format"
	"log"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/parser"
)

//go:embed schema.cue
var schemaSrc string

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: connectorgen DIR")
	}
	dir := os.Args[1]
	out, err := generateDir(dir)
	if err != nil {
		log.Fatal(err)
	}
	stale, err := filepath.Glob(filepath.Join(dir, "*_gen.go"))
	if err != nil {
		log.Fatal(err)
	}
	for _, f := range stale {
		if _, ok := out[f]; !ok {
			if err := os.Remove(f); err != nil {
				log.Fatal(err)
			}
		}
	}
	for name, src := range out {
		if err := os.WriteFile(name, src, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// generateDir reads the CUE files in dir and returns the Go files to write, keyed by path.
func generateDir(dir string) (map[string][]byte, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.cue"))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, p := range paths {
		if files[filepath.Base(p)], err = os.ReadFile(p); err != nil {
			return nil, err
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	out, err := generate(filepath.Base(filepath.Dir(abs)), filepath.Base(abs), files)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	res := map[string][]byte{}
	for name, src := range out {
		res[filepath.Join(dir, name)] = src
	}
	return res, nil
}

// method is one method of a connector.
type method struct {
	goName   string
	call     string
	args     []field
	body     *typ
	response *typ
	waits    bool
}

type field struct {
	name     string
	required bool
	t        *typ
}

// typ mirrors wf.Type. A named typ comes from a CUE definition and is written as a variable.
type typ struct {
	name   string // the definition name without #, or "" for an inline type
	goExpr string // a Go expression to write instead, such as wf.ConnectorParamsType
	kind   string // Any, Bool, Int, Double, String, List, Map
	elem   *typ
	fields []field // nil for a map with free keys
	enum   []string
}

type generator struct {
	named map[string]*typ
}

// cueFile is what one CUE file declares at its top level.
type cueFile struct {
	name    string   // the file name without .cue
	methods []string // keys of methods, in source order
	defs    []string // definition names without #
}

var versionRE = regexp.MustCompile(`^v[0-9]+((alpha|beta)[0-9]*)?$`)

// generate returns the Go files, keyed by file name, for the CUE files of
// service at version. files maps CUE file names to their content.
func generate(service, version string, files map[string][]byte) (map[string][]byte, error) {
	if !versionRE.MatchString(version) {
		return nil, fmt.Errorf("directory %q is not a version such as v1 or v1beta1", version)
	}
	ctx := cuecontext.New()
	schema := ctx.CompileString(schemaSrc, cue.Filename("schema.cue"))
	if err := schema.Err(); err != nil {
		return nil, err
	}
	methodSchema := schema.LookupPath(cue.ParsePath("#Method"))

	inst := build.NewContext().NewInstance("", nil)
	var decls []cueFile
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f, err := parser.ParseFile(name, files[name], parser.ParseComments)
		if err != nil {
			return nil, errorDetails(err)
		}
		if pkg := f.PackageName(); pkg != service {
			return nil, fmt.Errorf("%s: package is %q, want %q", name, pkg, service)
		}
		d, err := declarations(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		d.name = strings.TrimSuffix(name, ".cue")
		decls = append(decls, d)
		if err := inst.AddSyntax(f); err != nil {
			return nil, errorDetails(err)
		}
	}
	v := ctx.BuildInstance(inst)
	if err := v.Err(); err != nil {
		return nil, errorDetails(err)
	}

	g := &generator{named: map[string]*typ{}}
	prefix := "googleapis." + service + "." + version + "."
	byFile := map[string][]method{}
	for _, d := range decls {
		for _, name := range d.methods {
			mv := v.LookupPath(cue.MakePath(cue.Str("methods"), cue.Str(name)))
			if err := mv.Unify(methodSchema).Validate(); err != nil {
				return nil, fmt.Errorf("%s.cue: method %s does not match #Method: %w", d.name, name, errorDetails(err))
			}
			// Types are read from the definition as written: unifying with
			// #Method drops references to definitions.
			m, err := g.method(name, mv)
			if err != nil {
				return nil, fmt.Errorf("%s.cue: method %s: %w", d.name, name, err)
			}
			if !strings.HasPrefix(m.call, prefix) {
				return nil, fmt.Errorf("%s.cue: method %s: call %q does not start with %s", d.name, name, m.call, prefix)
			}
			segs := strings.Split(strings.TrimPrefix(m.call, prefix), ".")
			if len(segs) < 2 || segs[len(segs)-2] != d.name {
				return nil, fmt.Errorf("%s.cue: method %s: call %q belongs in the file of its resource, not %s.cue", d.name, name, m.call, d.name)
			}
			byFile[d.name] = append(byFile[d.name], m)
		}
	}

	out := map[string][]byte{}
	for _, d := range decls {
		var named []*typ
		for _, n := range d.defs {
			if t, ok := g.named[n]; ok {
				named = append(named, t)
			}
		}
		if len(byFile[d.name]) == 0 && len(named) == 0 {
			continue
		}
		src, err := write(service, d.name, byFile[d.name], named)
		if err != nil {
			return nil, err
		}
		out[d.name+"_gen.go"] = src
	}
	return out, nil
}

// declarations lists the methods and definitions that a file declares at its top level.
func declarations(f *ast.File) (cueFile, error) {
	var d cueFile
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.Field)
		if !ok {
			continue
		}
		label, _, err := ast.LabelName(fd.Label)
		if err != nil {
			return d, err
		}
		switch {
		case strings.HasPrefix(label, "#"):
			d.defs = append(d.defs, strings.TrimPrefix(label, "#"))
		case label == "methods":
			st, ok := fd.Value.(*ast.StructLit)
			if !ok {
				return d, errors.New("methods must be a struct")
			}
			for _, e := range st.Elts {
				mf, ok := e.(*ast.Field)
				if !ok {
					continue
				}
				name, _, err := ast.LabelName(mf.Label)
				if err != nil {
					return d, err
				}
				d.methods = append(d.methods, name)
			}
		}
	}
	return d, nil
}

func errorDetails(err error) error {
	return errors.New(cueerrors.Details(err, nil))
}

func (g *generator) method(name string, v cue.Value) (method, error) {
	m := method{goName: name}
	call, err := v.LookupPath(cue.ParsePath("call")).String()
	if err != nil {
		return m, fmt.Errorf("call: %w", err)
	}
	if !strings.HasPrefix(call, "googleapis.") {
		return m, fmt.Errorf("call %q does not start with %q", call, "googleapis.")
	}
	m.call = call
	if w := v.LookupPath(cue.ParsePath("waits")); w.Exists() {
		if m.waits, err = w.Bool(); err != nil {
			return m, fmt.Errorf("waits: %w", err)
		}
	}
	if args := v.LookupPath(cue.ParsePath("args")); args.Exists() {
		t, err := g.typeOf(args)
		if err != nil {
			return m, fmt.Errorf("args: %w", err)
		}
		if t.kind != "Map" || t.fields == nil {
			return m, errors.New("args must be a struct with fixed fields")
		}
		for _, f := range t.fields {
			if f.name == "body" || f.name == "connector_params" {
				return m, fmt.Errorf("args: %q is reserved", f.name)
			}
		}
		m.args = t.fields
	}
	if body := v.LookupPath(cue.ParsePath("body")); body.Exists() {
		if m.body, err = g.typeOf(body); err != nil {
			return m, fmt.Errorf("body: %w", err)
		}
	}
	if resp := v.LookupPath(cue.ParsePath("response")); resp.Exists() {
		if m.response, err = g.typeOf(resp); err != nil {
			return m, fmt.Errorf("response: %w", err)
		}
	}
	return m, nil
}

// typeOf converts a CUE type into a typ. A reference to a definition becomes a named typ.
func (g *generator) typeOf(v cue.Value) (*typ, error) {
	if _, p := v.ReferencePath(); len(p.Selectors()) == 1 && p.Selectors()[0].IsDefinition() {
		name := strings.TrimPrefix(p.Selectors()[0].String(), "#")
		if t, ok := g.named[name]; ok {
			return t, nil
		}
		t := &typ{name: name}
		g.named[name] = t // registered before the fields, so that a definition can refer to itself
		// Expr on a reference returns the reference, which hides the values of an enum.
		body, err := g.structure(cue.Dereference(v))
		if err != nil {
			return nil, fmt.Errorf("#%s: %w", name, err)
		}
		body.name = name
		*t = *body
		return t, nil
	}
	return g.structure(v)
}

func (g *generator) structure(v cue.Value) (*typ, error) {
	if op, alts := v.Expr(); op == cue.OrOp {
		var enum []string
		for _, a := range alts {
			s, err := a.String()
			if err != nil {
				return nil, fmt.Errorf("a disjunction must list string values: %v", a)
			}
			enum = append(enum, s)
		}
		return &typ{kind: "String", enum: enum}, nil
	}
	switch k := v.IncompleteKind(); k {
	case cue.TopKind:
		return &typ{kind: "Any"}, nil
	case cue.BoolKind:
		return &typ{kind: "Bool"}, nil
	case cue.IntKind:
		return &typ{kind: "Int"}, nil
	case cue.FloatKind, cue.NumberKind:
		return &typ{kind: "Double"}, nil
	case cue.StringKind:
		return &typ{kind: "String"}, nil
	case cue.ListKind:
		elem, err := g.typeOf(v.LookupPath(cue.MakePath(cue.AnyIndex)))
		if err != nil {
			return nil, fmt.Errorf("list element: %w", err)
		}
		return &typ{kind: "List", elem: elem}, nil
	case cue.StructKind:
		it, err := v.Fields(cue.Optional(true))
		if err != nil {
			return nil, err
		}
		t := &typ{kind: "Map"}
		for it.Next() {
			ft, err := g.typeOf(it.Value())
			if err != nil {
				return nil, fmt.Errorf("%s: %w", it.Selector().Unquoted(), err)
			}
			t.fields = append(t.fields, field{
				name:     it.Selector().Unquoted(),
				required: it.Selector().ConstraintType() == cue.RequiredConstraint,
				t:        ft,
			})
		}
		if t.fields == nil {
			if pv := v.LookupPath(cue.MakePath(cue.AnyString)); pv.Exists() {
				elem, err := g.typeOf(pv)
				if err != nil {
					return nil, fmt.Errorf("map value: %w", err)
				}
				t.elem = elem
			} else {
				t.fields = []field{} // an object without fields
			}
		}
		return t, nil
	default:
		return nil, fmt.Errorf("unsupported type %v", k)
	}
}

// write returns the Go file for the CUE file named file: its methods and the named types it declares.
func write(pkg, file string, methods []method, named []*typ) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by tools/connectorgen from %s.cue. DO NOT EDIT.\n\n", file)
	fmt.Fprintf(&b, "package %s\n\nimport wf %q\n", pkg, "github.com/oshiro3/go-google-workflows")

	for _, m := range methods {
		fmt.Fprintf(&b, "\n// %s calls %s.\n", m.goName, m.call)
		if m.waits {
			b.WriteString("// The call waits for the long-running operation to finish.\n")
		}
		fmt.Fprintf(&b, "type %s struct {\n", m.goName)
		for _, f := range m.args {
			fmt.Fprintf(&b, "\t%s any // %s%s\n", goField(f.name), f.name, requiredNote(f.required))
		}
		if m.body != nil {
			b.WriteString("\tBody any // body, required\n")
		}
		b.WriteString("\tConnectorParams any // connector_params\n\tResult wf.Variable\n}\n\n")
		fmt.Fprintf(&b, "func (%s) StepBody() {}\n\n// CallSpec implements wf.Caller.\nfunc (c %s) CallSpec() wf.CallSpec {\n\targs := wf.Args{}\n", m.goName, m.goName)
		put := func(name, goName string) {
			fmt.Fprintf(&b, "\tif c.%s != nil {\n\t\targs[%q] = c.%s\n\t}\n", goName, name, goName)
		}
		for _, f := range m.args {
			put(f.name, goField(f.name))
		}
		if m.body != nil {
			put("body", "Body")
		}
		put("connector_params", "ConnectorParams")
		fmt.Fprintf(&b, "\treturn wf.CallSpec{\n\t\tKind: wf.CallConnector,\n\t\tName: %q,\n\t\tArgs: args,\n\t\tResult: c.Result,\n", m.call)
		fmt.Fprintf(&b, "\t\tParams: params%s,\n", m.goName)
		if m.response != nil {
			fmt.Fprintf(&b, "\t\tResultType: %s,\n", typeExpr(m.response))
		}
		if m.waits {
			b.WriteString("\t\tWaits: true,\n")
		}
		b.WriteString("\t}\n}\n")

		params := &typ{kind: "Map", fields: slices.Clone(m.args)}
		if m.body != nil {
			params.fields = append(params.fields, field{name: "body", required: true, t: m.body})
		}
		params.fields = append(params.fields, field{name: "connector_params", t: &typ{goExpr: "wf.ConnectorParamsType"}})
		fmt.Fprintf(&b, "\nvar params%s = &%s\n", m.goName, typeLiteral(params))
	}

	if len(named) > 0 {
		b.WriteString("\n// Types from the CUE definitions in this file. They are filled in init so that\n// they can refer to each other.\nvar (\n")
		for _, t := range named {
			fmt.Fprintf(&b, "\ttype%s = new(wf.Type)\n", t.name)
		}
		b.WriteString(")\n\nfunc init() {\n")
		for _, t := range named {
			fmt.Fprintf(&b, "\t*type%s = %s\n", t.name, typeLiteral(t))
		}
		b.WriteString("}\n")
	}

	src, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format: %w\n%s", err, b.Bytes())
	}
	return src, nil
}

// typeExpr writes a *wf.Type expression: the variable of a named type, or a new literal.
func typeExpr(t *typ) string {
	if t.goExpr != "" {
		return t.goExpr
	}
	if t.name != "" {
		return "type" + t.name
	}
	return "&" + typeLiteral(t)
}

// typeLiteral writes a wf.Type composite literal.
func typeLiteral(t *typ) string {
	var parts []string
	parts = append(parts, "Kind: wf.Kind"+t.kind)
	if t.elem != nil {
		parts = append(parts, "Elem: "+typeExpr(t.elem))
	}
	if len(t.enum) > 0 {
		q := make([]string, len(t.enum))
		for i, e := range t.enum {
			q[i] = fmt.Sprintf("%q", e)
		}
		parts = append(parts, "Enum: []string{"+strings.Join(q, ", ")+"}")
	}
	if t.fields != nil {
		fs := make([]string, len(t.fields))
		for i, f := range t.fields {
			req := ""
			if f.required {
				req = ", Required: true"
			}
			fs[i] = fmt.Sprintf("{Name: %q%s, Type: %s}", f.name, req, typeExpr(f.t))
		}
		parts = append(parts, "Fields: []wf.TypeField{"+strings.Join(fs, ", ")+"}")
	}
	return "wf.Type{" + strings.Join(parts, ", ") + "}"
}

// goField turns a CUE key into a Go field name: max_delay becomes MaxDelay.
// The word id is written ID, as Go names do: workflow_id and workflowId both
// become WorkflowID, and message_ids becomes MessageIDs.
func goField(name string) string {
	var b strings.Builder
	for p := range strings.SplitSeq(name, "_") {
		for _, w := range camelWords(p) {
			switch strings.ToLower(w) {
			case "id":
				b.WriteString("ID")
			case "ids":
				b.WriteString("IDs")
			default:
				b.WriteString(strings.ToUpper(w[:1]) + w[1:])
			}
		}
	}
	return b.String()
}

// camelWords splits pageToken into page and Token.
func camelWords(s string) []string {
	var words []string
	start := 0
	for i := 1; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' && s[i-1] >= 'a' && s[i-1] <= 'z' {
			words = append(words, s[start:i])
			start = i
		}
	}
	if start < len(s) {
		words = append(words, s[start:])
	}
	return words
}

func requiredNote(required bool) string {
	if required {
		return ", required"
	}
	return ""
}
