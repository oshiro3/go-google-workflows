package workflows

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Format is the output format of Emit.
type Format int

const (
	// YAML is a Workflows YAML that can be deployed as it is.
	// A workflow with parameters cannot be written in this format.
	YAML Format = iota
	// TerraformTemplate is a template for Terraform's templatefile.
	// Expressions are written as $${...} and parameters as ${name}.
	// "${" and "%{" in literal strings are escaped as "$${" and "%%{".
	TerraformTemplate
)

// rules decide how expressions, parameters and literal strings are written.
type rules interface {
	Expr(text string) string
	Param(name string) (string, error)
	String(s string) string
}

type yamlRules struct{}

func (yamlRules) Expr(text string) string { return "${" + text + "}" }
func (yamlRules) Param(name string) (string, error) {
	return "", fmt.Errorf("parameter %q has no value; use TerraformTemplate to write parameters", name)
}
func (yamlRules) String(s string) string { return s }

type terraformRules struct{}

var terraformEscaper = strings.NewReplacer("${", "$${", "%{", "%%{")

func (terraformRules) Expr(text string) string           { return "$${" + text + "}" }
func (terraformRules) Param(name string) (string, error) { return "${" + name + "}", nil }
func (terraformRules) String(s string) string            { return terraformEscaper.Replace(s) }

// Emit writes the workflow in the given format.
// The same input always gives the same bytes.
func Emit(a *ResolvedAST, f Format) ([]byte, error) {
	var r rules
	switch f {
	case YAML:
		r = yamlRules{}
	case TerraformTemplate:
		r = terraformRules{}
	default:
		return nil, fmt.Errorf("unknown format %d", f)
	}
	e := &emitter{rules: r}
	root := mapping()
	for _, s := range a.subs {
		k := str(s.name)
		k.HeadComment = comment(s.comment)
		root.Content = append(root.Content, k, e.subworkflow(s))
	}
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}, HeadComment: comment(a.comment)}
	if e.err != nil {
		return nil, e.err
	}
	out, err := dump(doc)
	if err != nil {
		return nil, err
	}
	if err := checkPlainParams(out, e.plain); err != nil {
		return nil, err
	}
	return out, nil
}

func dump(n *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// checkPlainParams makes sure that every parameter written as a whole value
// appears without quotes, so that the filled value keeps its own kind.
func checkPlainParams(out []byte, plain []string) error {
	for _, p := range plain {
		if !bytes.Contains(out, []byte(": "+p+"\n")) && !bytes.Contains(out, []byte("- "+p+"\n")) {
			return fmt.Errorf("parameter text %q cannot be written without quotes", p)
		}
	}
	return nil
}

type emitter struct {
	rules rules
	err   error
	plain []string // parameter texts written as whole values
}

func (e *emitter) fail(err error) {
	if e.err == nil {
		e.err = err
	}
}

func mapping() *yaml.Node  { return &yaml.Node{Kind: yaml.MappingNode} }
func sequence() *yaml.Node { return &yaml.Node{Kind: yaml.SequenceNode} }
func str(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func comment(c string) string {
	if c == "" {
		return ""
	}
	lines := strings.Split(c, "\n")
	for i, l := range lines {
		lines[i] = "# " + l
	}
	return strings.Join(lines, "\n")
}

func put(m *yaml.Node, key string, v *yaml.Node) {
	m.Content = append(m.Content, str(key), v)
}

func (e *emitter) subworkflow(s *SubworkflowNode) *yaml.Node {
	m := mapping()
	if len(s.params) > 0 {
		ps := sequence()
		ps.Style = yaml.FlowStyle
		for _, p := range s.params {
			if d, ok := s.defaults[p]; ok {
				pm := mapping()
				pm.Style = yaml.FlowStyle
				put(pm, p, e.value(d))
				ps.Content = append(ps.Content, pm)
				continue
			}
			ps.Content = append(ps.Content, str(p))
		}
		put(m, "params", ps)
	}
	put(m, "steps", e.steps(s.steps))
	return m
}

func (e *emitter) steps(ss []*StepNode) *yaml.Node {
	seq := sequence()
	for _, s := range ss {
		item := mapping()
		item.HeadComment = comment(s.comment)
		put(item, s.name, e.body(s))
		seq.Content = append(seq.Content, item)
	}
	return seq
}

// call writes the call, args and result keys of a call into m.
func (e *emitter) call(m *yaml.Node, b *CallNode) {
	put(m, "call", str(b.name))
	if len(b.args) > 0 {
		args := mapping()
		for _, a := range b.args {
			put(args, a.name, e.value(a.value))
		}
		put(m, "args", args)
	}
	if b.result != "" {
		put(m, "result", str(b.result))
	}
}

func (e *emitter) body(s *StepNode) *yaml.Node {
	m := mapping()
	switch b := s.body.(type) {
	case *AssignNode:
		put(m, "assign", e.assign(b))
	case *CallNode:
		e.call(m, b)
	case *SwitchNode:
		conds := sequence()
		for _, c := range b.conds {
			conds.Content = append(conds.Content, e.condition(c))
		}
		put(m, "switch", conds)
		if b.next != "" {
			put(m, "next", str(b.next))
		}
	case *ForNode:
		put(m, "for", e.forLoop(b))
	case *ParallelNode:
		put(m, "parallel", e.parallel(b))
	case *TryNode:
		if b.call != nil {
			t := mapping()
			e.call(t, b.call)
			put(m, "try", t)
		} else {
			put(m, "try", e.stepsMap(b.steps))
		}
		if b.retry != nil {
			put(m, "retry", e.retry(b.retry))
		}
		if b.except != nil {
			ex := mapping()
			put(ex, "as", str(b.except.as))
			if len(b.except.steps) > 0 {
				put(ex, "steps", e.steps(b.except.steps))
			}
			put(m, "except", ex)
		}
	case *ReturnNode:
		put(m, "return", e.value(b.value))
	case *RaiseNode:
		put(m, "raise", e.value(b.value))
	case *JumpNode:
		put(m, "next", str(b.to))
	case *StepsNode:
		put(m, "steps", e.steps(b.steps))
	}
	if s.next != "" {
		put(m, "next", str(s.next))
	}
	return m
}

func (e *emitter) stepsMap(ss []*StepNode) *yaml.Node {
	m := mapping()
	put(m, "steps", e.steps(ss))
	return m
}

func (e *emitter) assign(a *AssignNode) *yaml.Node {
	seq := sequence()
	for _, r := range a.rows {
		row := mapping()
		row.HeadComment = comment(r.comment)
		put(row, e.exprText(r.target), e.value(r.value))
		seq.Content = append(seq.Content, row)
	}
	return seq
}

func (e *emitter) condition(c *ConditionNode) *yaml.Node {
	m := mapping()
	m.HeadComment = comment(c.comment)
	put(m, "condition", e.value(c.cond))
	if c.steps != nil {
		put(m, "steps", e.steps(c.steps))
	}
	if c.assign != nil {
		put(m, "assign", e.assign(c.assign))
	}
	if c.ret != nil {
		put(m, "return", e.value(c.ret.value))
	}
	if c.raise != nil {
		put(m, "raise", e.value(c.raise.value))
	}
	if c.next != "" {
		put(m, "next", str(c.next))
	}
	return m
}

func (e *emitter) forLoop(f *ForNode) *yaml.Node {
	m := mapping()
	put(m, "value", str(f.value))
	if f.index != "" {
		put(m, "index", str(f.index))
	}
	if f.isRange {
		r := sequence()
		r.Style = yaml.FlowStyle
		r.Content = append(r.Content, e.value(f.from), e.value(f.to))
		put(m, "range", r)
	} else {
		put(m, "in", e.value(f.in))
	}
	put(m, "steps", e.steps(f.steps))
	return m
}

func (e *emitter) parallel(p *ParallelNode) *yaml.Node {
	m := mapping()
	if p.policy != "" {
		put(m, "exception_policy", str(p.policy))
	}
	if len(p.shared) > 0 {
		sh := sequence()
		sh.Style = yaml.FlowStyle
		for _, s := range p.shared {
			sh.Content = append(sh.Content, str(s))
		}
		put(m, "shared", sh)
	}
	if p.limit != nil {
		put(m, "concurrency_limit", e.value(p.limit))
	}
	if p.loop != nil {
		put(m, "for", e.forLoop(p.loop))
	} else {
		bs := sequence()
		for _, b := range p.branches {
			item := mapping()
			put(item, b.name, e.stepsMap(b.steps))
			bs.Content = append(bs.Content, item)
		}
		put(m, "branches", bs)
	}
	return m
}

func (e *emitter) retry(r *retryNode) *yaml.Node {
	if r.policy != nil {
		return e.value(r.policy)
	}
	m := mapping()
	switch {
	case r.predSub != nil:
		put(m, "predicate", str(e.rules.Expr(r.predSub.name)))
	case r.predicate != nil:
		put(m, "predicate", e.value(r.predicate))
	}
	if r.maxRetries != nil {
		put(m, "max_retries", e.value(r.maxRetries))
	}
	if b := r.backoff; b != nil {
		bm := mapping()
		if b.initialDelay != nil {
			put(bm, "initial_delay", e.value(b.initialDelay))
		}
		if b.maxDelay != nil {
			put(bm, "max_delay", e.value(b.maxDelay))
		}
		if b.multiplier != nil {
			put(bm, "multiplier", e.value(b.multiplier))
		}
		put(m, "backoff", bm)
	}
	return m
}

// value writes a value in YAML context.
func (e *emitter) value(x Expr) *yaml.Node {
	switch v := x.(type) {
	case litExpr:
		switch lv := v.v.(type) {
		case nil:
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
		case bool:
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(lv)}
		case int64:
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(lv, 10)}
		case float64:
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: formatFloat(lv)}
		case string:
			return str(e.rules.String(lv))
		}
	case listExpr:
		seq := sequence()
		for _, i := range v.items {
			seq.Content = append(seq.Content, e.value(i))
		}
		return seq
	case mapExpr:
		m := mapping()
		for _, en := range v.entries {
			put(m, e.rules.String(en.key), e.value(en.val))
		}
		return m
	case paramExpr:
		t := e.param(v.name)
		e.plain = append(e.plain, t)
		return &yaml.Node{Kind: yaml.ScalarNode, Value: t}
	case strExpr:
		var b strings.Builder
		for _, part := range v.parts {
			switch pt := part.(type) {
			case litExpr:
				s, _ := pt.v.(string)
				b.WriteString(e.rules.String(s))
			case paramExpr:
				b.WriteString(e.param(pt.name))
			}
		}
		return str(b.String())
	}
	return str(e.rules.Expr(e.exprText(x)))
}

func (e *emitter) param(name string) string {
	t, err := e.rules.Param(name)
	if err != nil {
		e.fail(err)
	}
	return t
}

func formatFloat(f float64) string {
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eEnN") {
		s += ".0"
	}
	return s
}

// Operator precedence, from the "Order of operations" table of the Workflows
// data types reference (checked on 2026-12-26). A larger number binds tighter.
//
//	()                        parentheses
//	. []                      field and index access
//	not                       boolean NOT
//	-                         unary minus
//	* / // %                  multiplication, division, floor division, remainder
//	+ -                       addition, subtraction
//	< <= >= > == != in        comparison, equality, membership
//	and                       boolean AND
//	or                        boolean OR
//
// The reference does not state how operators of the same precedence group,
// so an operand with the same precedence as its operator always gets parentheses.
const (
	precRaw = iota // RawExpr: unknown text, always parenthesized as an operand
	precOr
	precAnd
	precCompare
	precAdd
	precMul
	precNeg
	precNot
	precAccess
	precAtom
)

var binaryPrec = map[string]int{
	"or":  precOr,
	"and": precAnd,
	"<":   precCompare, "<=": precCompare, ">=": precCompare, ">": precCompare,
	"==": precCompare, "!=": precCompare, "in": precCompare,
	"+": precAdd, "-": precAdd,
	"*": precMul, "/": precMul, "//": precMul, "%": precMul,
}

func exprPrec(x Expr) int {
	switch v := x.(type) {
	case binaryExpr:
		return binaryPrec[v.op]
	case unaryExpr:
		if v.op == "not" {
			return precNot
		}
		return precNeg
	case fieldExpr, indexExpr:
		return precAccess
	case rawExpr:
		return precRaw
	case litExpr:
		// A negative number is written with a leading minus, like unary minus.
		switch n := v.v.(type) {
		case int64:
			if n < 0 {
				return precNeg
			}
		case float64:
			if n < 0 || (n == 0 && math.Signbit(n)) {
				return precNeg
			}
		}
	}
	return precAtom
}

// exprText writes an expression without the surrounding ${}.
func (e *emitter) exprText(x Expr) string {
	switch v := x.(type) {
	case litExpr:
		switch lv := v.v.(type) {
		case nil:
			return "null"
		case bool:
			return strconv.FormatBool(lv)
		case int64:
			return strconv.FormatInt(lv, 10)
		case float64:
			return formatFloat(lv)
		case string:
			return quote(e.rules.String(lv))
		}
	case Var:
		return v.Name()
	case fieldExpr:
		if isIdent(v.name) {
			return e.operand(v.x, precAccess) + "." + v.name
		}
		return e.operand(v.x, precAccess) + "[" + quote(e.rules.String(v.name)) + "]"
	case indexExpr:
		return e.operand(v.x, precAccess) + "[" + e.exprText(v.i) + "]"
	case unaryExpr:
		// A unary operand binds at least as tightly as the operator itself, so
		// "not not x" needs no parentheses. Unary minus before another minus gets
		// parentheses so that the text never contains "--".
		if v.op == "not" {
			return "not " + e.operand(v.x, precNot)
		}
		if exprPrec(v.x) == precNeg {
			return "-(" + e.exprText(v.x) + ")"
		}
		return "-" + e.operand(v.x, precNeg)
	case binaryExpr:
		p := binaryPrec[v.op]
		return e.operand(v.l, p+1) + " " + v.op + " " + e.operand(v.r, p+1)
	case funcExpr:
		args := make([]string, len(v.args))
		for i, a := range v.args {
			args[i] = e.exprText(a)
		}
		return v.name + "(" + strings.Join(args, ", ") + ")"
	case paramExpr:
		return e.param(v.name)
	case strExpr:
		var b strings.Builder
		for _, part := range v.parts {
			switch pt := part.(type) {
			case litExpr:
				s, _ := pt.v.(string)
				b.WriteString(escapeQuoted(e.rules.String(s)))
			case paramExpr:
				b.WriteString(e.param(pt.name))
			}
		}
		return `"` + b.String() + `"`
	case rawExpr:
		return e.rules.String(v.text)
	case builtinExpr:
		return v.name
	case listExpr:
		items := make([]string, len(v.items))
		for i, it := range v.items {
			items[i] = e.exprText(it)
		}
		return "[" + strings.Join(items, ", ") + "]"
	case mapExpr:
		items := make([]string, len(v.entries))
		for i, en := range v.entries {
			items[i] = quote(e.rules.String(en.key)) + ": " + e.exprText(en.val)
		}
		return "{" + strings.Join(items, ", ") + "}"
	}
	e.fail(fmt.Errorf("cannot write expression of type %T", x))
	return ""
}

// operand writes x, with parentheses when its precedence is lower than min.
// Pass the operator's precedence plus one to also parenthesize operands of the same precedence.
func (e *emitter) operand(x Expr, min int) string {
	t := e.exprText(x)
	if exprPrec(x) < min {
		return "(" + t + ")"
	}
	return t
}

func quote(s string) string { return `"` + escapeQuoted(s) + `"` }

func escapeQuoted(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return r.Replace(s)
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		switch {
		case c == '_', 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z':
		case '0' <= c && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// lengthRules write an expression as Workflows counts its length: without parameters.
type lengthRules struct{}

func (lengthRules) Expr(text string) string      { return text }
func (lengthRules) Param(string) (string, error) { return "", nil }
func (lengthRules) String(s string) string       { return s }

func renderExprForLength(x Expr) string {
	e := &emitter{rules: lengthRules{}}
	return e.exprText(x)
}

// compareRules keep parameter names so that two subworkflows can be compared.
type compareRules struct{ yamlRules }

func (compareRules) Param(name string) (string, error) { return "${" + name + "}", nil }

func emitSubworkflowForCompare(n *SubworkflowNode) ([]byte, error) {
	e := &emitter{rules: compareRules{}}
	node := e.subworkflow(n)
	if e.err != nil {
		return nil, e.err
	}
	if node == nil {
		return nil, errors.New("empty subworkflow")
	}
	return dump(node)
}
