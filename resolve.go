package workflows

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// Code identifies the kind of a violation.
type Code string

const (
	CodeNoMain              Code = "no-main"
	CodeEmptyName           Code = "empty-name"
	CodeDuplicateStep       Code = "duplicate-step"
	CodeReservedStepName    Code = "reserved-step-name"
	CodeDuplicateParam      Code = "duplicate-param"
	CodeInvalidDefault      Code = "invalid-default"
	CodeSubworkflowConflict Code = "subworkflow-conflict"
	CodeUnknownJump         Code = "unknown-jump"
	CodeJumpAcrossBoundary  Code = "jump-across-boundary"
	CodeBreakOutsideFor     Code = "break-outside-for"
	CodeNextNotAllowed      Code = "next-not-allowed"
	CodeNoBody              Code = "no-body"
	CodeUnknownBody         Code = "unknown-body"
	CodeUnboundVar          Code = "unbound-var"
	CodeInvalidValue        Code = "invalid-value"
	CodeInvalidStr          Code = "invalid-str"
	CodeInvalidTarget       Code = "invalid-target"
	CodeKindMismatch        Code = "kind-mismatch"
	CodeAssignCount         Code = "assign-count"
	CodeSwitchCount         Code = "switch-count"
	CodeConditionBody       Code = "condition-body"
	CodeExprTooLong         Code = "expr-too-long"
	CodeTryDirectFor        Code = "try-direct-for"
	CodeTryBody             Code = "try-body"
	CodeRetryPolicy         Code = "retry-policy"
	CodeParallelBody        Code = "parallel-body"
	CodeParallelBranchCount Code = "parallel-branch-count"
	CodeParallelDepth       Code = "parallel-depth"
	CodeParallelReturn      Code = "parallel-return"
	CodeParallelNotShared   Code = "parallel-not-shared"
	CodeSubworkflowArgs     Code = "subworkflow-args"
	CodeRawCallName         Code = "raw-call-name"
	CodeUnsupportedCallKind Code = "unsupported-call-kind"
	CodeCallArgs            Code = "call-args"
	CodeUnknownField        Code = "unknown-field"
	CodeBlockingInExpr      Code = "blocking-in-expr"
)

// Limits from the Cloud Workflows quotas and syntax reference.
const (
	maxAssignRows   = 50
	maxConditions   = 50
	maxExprLen      = 400
	minBranches     = 2
	maxBranches     = 10
	maxParallelNest = 2
)

// Violation is one error found by Resolve.
type Violation struct {
	Code    Code
	Path    Path
	Message string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s: %s: %s", strings.Join(v.Path, "/"), v.Code, v.Message)
}

// Violations is the error returned by Resolve. It holds every violation found.
type Violations []Violation

func (vs Violations) Error() string {
	lines := make([]string, len(vs))
	for i, v := range vs {
		lines[i] = v.String()
	}
	return strings.Join(lines, "\n")
}

// Resolve checks the workflow against the Workflows syntax and returns the
// ResolvedAST. When it finds violations, it returns all of them as Violations
// and no ResolvedAST.
func Resolve(w Workflow) (*ResolvedAST, error) {
	r := &resolver{ast: &ResolvedAST{comment: w.Comment}, byDef: map[*SubworkflowDef]*SubworkflowNode{}, byName: map[string]*SubworkflowNode{}}
	if w.Main == nil {
		r.report(CodeNoMain, nil, "the workflow has no main")
		return nil, r.vs
	}
	if w.Main.name != "main" {
		r.report(CodeNoMain, Path{w.Main.name}, "the main subworkflow must be named main")
	}
	r.subworkflow(w.Main)
	r.checkConflicts()
	if len(r.vs) > 0 {
		return nil, r.vs
	}
	return r.ast, nil
}

type resolver struct {
	ast    *ResolvedAST
	vs     Violations
	byDef  map[*SubworkflowDef]*SubworkflowNode
	byName map[string]*SubworkflowNode
	others []conflict
}

type conflict struct {
	name string
	a, b *SubworkflowNode
}

func (r *resolver) report(c Code, p Path, format string, args ...any) {
	r.vs = append(r.vs, Violation{Code: c, Path: slices.Clone(p), Message: fmt.Sprintf(format, args...)})
}

// subworkflow resolves def once and returns its node.
func (r *resolver) subworkflow(def *SubworkflowDef) *SubworkflowNode {
	if n, ok := r.byDef[def]; ok {
		return n
	}
	n := &SubworkflowNode{name: def.name, comment: def.comment}
	r.byDef[def] = n
	if prev, ok := r.byName[def.name]; ok {
		r.others = append(r.others, conflict{name: def.name, a: prev, b: n})
	} else {
		r.byName[def.name] = n
		r.ast.subs = append(r.ast.subs, n)
	}
	p := Path{def.name}
	if def.name == "" {
		r.report(CodeEmptyName, p, "a subworkflow has no name")
	}
	s := &scope{r: r, sub: def.name, steps: map[string]*stepInfo{}, assigned: map[string]bool{}, writes: map[string]int{}, results: map[string]resultBinding{}}
	for _, v := range def.params {
		if !v.Bound() {
			r.report(CodeEmptyName, p, "a parameter has no name")
			continue
		}
		if slices.Contains(n.params, v.Name()) {
			r.report(CodeDuplicateParam, p, "parameter %q is declared twice", v.Name())
		}
		n.params = append(n.params, v.Name())
		s.assigned[v.Name()] = true
		s.write(v.Name())
		if d, ok := def.defaults[v.Name()]; ok {
			e := s.value(d, p)
			if !isLiteral(e) {
				r.report(CodeInvalidDefault, p, "the default value of parameter %q must be a literal", v.Name())
			}
			if n.defaults == nil {
				n.defaults = map[string]Expr{}
			}
			n.defaults[v.Name()] = e
		}
	}
	n.steps = s.steps_(def.steps, p, ctx{boundary: 0})
	s.checkJumps()
	s.checkResultPaths()
	return n
}

// isLiteral reports whether e is null, a boolean, a number, a string,
// or a list or map that holds only literals.
func isLiteral(e Expr) bool {
	switch x := e.(type) {
	case litExpr:
		return true
	case listExpr:
		return !slices.ContainsFunc(x.items, func(i Expr) bool { return !isLiteral(i) })
	case mapExpr:
		return !slices.ContainsFunc(x.entries, func(en mapEntry) bool { return !isLiteral(en.val) })
	}
	return false
}

// checkConflicts reports subworkflows that share a name but differ in content.
func (r *resolver) checkConflicts() {
	if len(r.vs) > 0 {
		return
	}
	for _, c := range r.others {
		a, errA := emitSubworkflowForCompare(c.a)
		b, errB := emitSubworkflowForCompare(c.b)
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			r.report(CodeSubworkflowConflict, Path{c.name}, "two different subworkflows are named %q", c.name)
		}
	}
}

// ctx is the position of a step list.
type ctx struct {
	boundary      int // id of the nearest for loop or parallel branch; 0 at the top
	inFor         bool
	parallelDepth int
	inParallel    bool
	// outer holds the variables assigned outside the nearest parallel step, and shared its shared variables.
	outer  map[string]bool
	shared map[string]bool
}

type stepInfo struct {
	boundary int
}

type jump struct {
	path     Path
	to       string
	boundary int
	inFor    bool
}

// scope holds the state of one subworkflow.
type scope struct {
	r          *resolver
	sub        string
	steps      map[string]*stepInfo
	jumps      []jump
	assigned   map[string]bool
	boundaries int
	// writes counts the assignments to each variable, results holds the
	// variables that receive a call result of a known type, and uses holds
	// the field and index paths from variables. See resulttype.go.
	writes  map[string]int
	results map[string]resultBinding
	uses    []refUse
}

func (s *scope) newBoundary() int {
	s.boundaries++
	return s.boundaries
}

func (s *scope) steps_(ss Steps, parent Path, c ctx) []*StepNode {
	out := make([]*StepNode, 0, len(ss))
	for _, st := range ss {
		out = append(out, s.step(st, parent, c))
	}
	return out
}

func (s *scope) step(st Step, parent Path, c ctx) *StepNode {
	p := append(slices.Clip(parent), st.Name)
	n := &StepNode{name: st.Name, comment: st.Comment, labels: slices.Clone(st.Labels), next: st.Next}
	switch {
	case st.Name == "":
		s.r.report(CodeEmptyName, p, "a step has no name")
	case s.steps[st.Name] != nil:
		s.r.report(CodeDuplicateStep, p, "step %q is defined twice in subworkflow %q", st.Name, s.sub)
	default:
		s.steps[st.Name] = &stepInfo{boundary: c.boundary}
	}
	// Workflows defines break and continue as jump targets in every for loop.
	if c.inFor && (st.Name == Break || st.Name == Continue) {
		s.r.report(CodeReservedStepName, p, "a step inside a for loop cannot be named %q", st.Name)
	}
	if st.Do == nil {
		if st.Next == "" {
			s.r.report(CodeNoBody, p, "the step has no body")
		} else {
			s.addJump(p, st.Next, c)
		}
		n.body, n.next = &JumpNode{to: st.Next}, ""
		return n
	}
	if st.Next != "" {
		switch st.Do.(type) {
		case Assign, Caller, *SubCall, Switch:
		default:
			s.r.report(CodeNextNotAllowed, p, "next cannot be used with this step body")
		}
		s.addJump(p, st.Next, c)
	}
	n.body = s.body(st.Do, p, c)
	return n
}

func (s *scope) addJump(p Path, to string, c ctx) {
	s.jumps = append(s.jumps, jump{path: p, to: to, boundary: c.boundary, inFor: c.inFor})
}

func (s *scope) checkJumps() {
	for _, j := range s.jumps {
		switch j.to {
		case End:
		case Break, Continue:
			if !j.inFor {
				s.r.report(CodeBreakOutsideFor, j.path, "%s can be used only inside a for loop", j.to)
			}
		default:
			t, ok := s.steps[j.to]
			switch {
			case !ok:
				s.r.report(CodeUnknownJump, j.path, "next refers to unknown step %q", j.to)
			case t.boundary != j.boundary:
				s.r.report(CodeJumpAcrossBoundary, j.path, "next to %q crosses the boundary of a for loop or a parallel branch", j.to)
			}
		}
	}
}

func (s *scope) body(b Body, p Path, c ctx) Node {
	switch x := b.(type) {
	case Steps:
		return &StepsNode{steps: s.steps_(x, p, c)}
	case Assign:
		return s.assign(x, p, c)
	case Switch:
		return s.switch_(x, p, c)
	case Return:
		if c.inParallel {
			s.r.report(CodeParallelReturn, p, "return cannot be used inside a parallel step")
		}
		return &ReturnNode{value: s.value(x.Value, p)}
	case Raise:
		return &RaiseNode{value: s.value(x.Value, p)}
	case Jump:
		s.addJump(p, x.To, c)
		return &JumpNode{to: x.To}
	case *ForLoop:
		return s.for_(x, p, c)
	case Try:
		return s.try(x, p, c)
	case Parallel:
		return s.parallel(x, p, c)
	case *SubCall:
		return s.subCall(x, p, c)
	case Caller:
		return s.call(x.CallSpec(), p, c)
	default:
		s.r.report(CodeUnknownBody, p, "unknown step body %T", b)
		return &JumpNode{}
	}
}

func (s *scope) assign(a Assign, p Path, c ctx) *AssignNode {
	if len(a) == 0 || len(a) > maxAssignRows {
		s.r.report(CodeAssignCount, p, "an assign step must have 1 to %d rows, got %d", maxAssignRows, len(a))
	}
	n := &AssignNode{rows: make([]assignRowNode, 0, len(a))}
	for _, row := range a {
		t := toExpr(row.Target)
		root := rootVar(t)
		if !isTarget(t) {
			s.r.report(CodeInvalidTarget, p, "the assign target must be a variable, a field or an index of a variable")
		}
		s.expr(t, p)
		v := s.value(row.Value, p)
		if k := root.Kind(); k != KindAny && t == Expr(root) {
			if lk, ok := literalKind(v); ok && lk != k {
				s.r.report(CodeKindMismatch, p, "variable %q is %s but is assigned a %s value", root.Name(), k, lk)
			}
		}
		s.assigned_(root, p, c)
		n.rows = append(n.rows, assignRowNode{comment: row.Comment, target: t, value: v})
	}
	return n
}

// assigned_ records an assignment and checks the shared variables of the enclosing parallel step.
func (s *scope) assigned_(v Var, p Path, c ctx) {
	if !v.Bound() {
		return
	}
	s.write(v.Name())
	if c.inParallel && c.outer[v.Name()] && !c.shared[v.Name()] {
		s.r.report(CodeParallelNotShared, p, "variable %q of the parent scope is assigned in a parallel step but is not shared", v.Name())
	}
	if !c.inParallel {
		s.assigned[v.Name()] = true
	}
}

func (s *scope) switch_(sw Switch, p Path, c ctx) *SwitchNode {
	if len(sw.Conditions) == 0 || len(sw.Conditions) > maxConditions {
		s.r.report(CodeSwitchCount, p, "a switch step must have 1 to %d conditions, got %d", maxConditions, len(sw.Conditions))
	}
	n := &SwitchNode{next: sw.Next}
	if sw.Next != "" {
		s.addJump(p, sw.Next, c)
	}
	for i, cond := range sw.Conditions {
		cp := append(slices.Clip(p), fmt.Sprintf("condition[%d]", i))
		cn := &ConditionNode{comment: cond.Comment, cond: s.value(cond.If, cp), next: cond.Next}
		used := 0
		if cond.Next != "" {
			// next can also follow assign in the same condition.
			if cond.Assign == nil {
				used++
			}
			s.addJump(cp, cond.Next, c)
		}
		if cond.Steps != nil {
			used++
			cn.steps = s.steps_(cond.Steps, p, c)
		}
		if cond.Assign != nil {
			used++
			cn.assign = s.assign(cond.Assign, cp, c)
		}
		if cond.Return != nil {
			used++
			if c.inParallel {
				s.r.report(CodeParallelReturn, cp, "return cannot be used inside a parallel step")
			}
			cn.ret = &ReturnNode{value: s.value(cond.Return.Value, cp)}
		}
		if cond.Raise != nil {
			used++
			cn.raise = &RaiseNode{value: s.value(cond.Raise.Value, cp)}
		}
		if used != 1 {
			s.r.report(CodeConditionBody, cp, "a condition must have exactly one of next, steps, assign (optionally with next), return and raise")
		}
		n.conds = append(n.conds, cn)
	}
	return n
}

func (s *scope) forNode(f *ForLoop, p Path, c ctx) *ForNode {
	n := &ForNode{value: f.value.Name(), index: f.index.Name(), isRange: f.isRange}
	if f.isRange {
		n.from, n.to = s.value(f.from, p), s.value(f.to, p)
	} else {
		n.in = s.value(f.in, p)
	}
	s.write(n.value)
	s.write(n.index)
	inner := c
	inner.boundary = s.newBoundary()
	inner.inFor = true
	n.steps = s.steps_(f.steps, p, inner)
	return n
}

func (s *scope) for_(f *ForLoop, p Path, c ctx) *ForNode {
	if f == nil {
		s.r.report(CodeNoBody, p, "the for loop is nil")
		return &ForNode{}
	}
	return s.forNode(f, p, c)
}

func (s *scope) try(t Try, p Path, c ctx) *TryNode {
	for _, st := range t.Steps {
		if _, ok := st.Do.(*ForLoop); ok {
			s.r.report(CodeTryDirectFor, append(slices.Clip(p), st.Name), "a for loop directly in a try body fails to deploy; put it in a step with nested steps")
		}
	}
	n := &TryNode{}
	switch {
	case (t.Steps == nil) == (t.Call == nil):
		s.r.report(CodeTryBody, p, "a try step must have exactly one of steps and call")
	case t.Call != nil:
		n.call = s.call(t.Call.CallSpec(), p, c)
	default:
		n.steps = s.steps_(t.Steps, p, c)
	}
	if t.Retry != nil {
		n.retry = s.retry(t.Retry, p)
	}
	if t.Except != nil {
		e := &ExceptNode{as: t.Except.as.Name()}
		s.write(e.as)
		e.steps = s.steps_(t.Except.steps, p, c)
		n.except = e
	}
	return n
}

func (s *scope) retry(rt *Retry, p Path) *retryNode {
	n := &retryNode{}
	if rt.Policy != nil {
		if rt.Predicate != nil || rt.MaxRetries != nil || rt.Backoff != nil {
			s.r.report(CodeRetryPolicy, p, "a retry uses either Policy or the other fields")
		}
		n.policy = s.value(rt.Policy, p)
		return n
	}
	if sub, ok := rt.Predicate.(*SubworkflowDef); ok {
		n.predSub = s.r.subworkflow(sub)
	} else if rt.Predicate != nil {
		n.predicate = s.value(rt.Predicate, p)
	}
	if rt.MaxRetries != nil {
		n.maxRetries = s.value(rt.MaxRetries, p)
	}
	if b := rt.Backoff; b != nil {
		n.backoff = &backoffNode{}
		if b.InitialDelay != nil {
			n.backoff.initialDelay = s.value(b.InitialDelay, p)
		}
		if b.MaxDelay != nil {
			n.backoff.maxDelay = s.value(b.MaxDelay, p)
		}
		if b.Multiplier != nil {
			n.backoff.multiplier = s.value(b.Multiplier, p)
		}
	}
	return n
}

func (s *scope) parallel(pl Parallel, p Path, c ctx) *ParallelNode {
	n := &ParallelNode{policy: pl.ExceptionPolicy}
	if pl.ConcurrencyLimit != nil {
		n.limit = s.value(pl.ConcurrencyLimit, p)
	}
	inner := c
	inner.parallelDepth++
	inner.inParallel = true
	if inner.parallelDepth > maxParallelNest {
		s.r.report(CodeParallelDepth, p, "parallel steps can be nested up to %d levels", maxParallelNest)
	}
	if !c.inParallel {
		inner.outer = s.assigned
	}
	inner.shared = map[string]bool{}
	for _, v := range pl.Shared {
		if v == nil || !v.variable().Bound() {
			s.r.report(CodeUnboundVar, p, "a shared variable is not bound")
			continue
		}
		name := v.variable().Name()
		n.shared = append(n.shared, name)
		inner.shared[name] = true
	}
	switch {
	case len(pl.Branches) > 0 && pl.For != nil, len(pl.Branches) == 0 && pl.For == nil:
		s.r.report(CodeParallelBody, p, "a parallel step has exactly one of Branches and For")
	case pl.For != nil:
		n.loop = s.forNode(pl.For, p, inner)
	default:
		if len(pl.Branches) < minBranches || len(pl.Branches) > maxBranches {
			s.r.report(CodeParallelBranchCount, p, "a parallel step must have %d to %d branches, got %d", minBranches, maxBranches, len(pl.Branches))
		}
		for _, b := range pl.Branches {
			bc := inner
			bc.boundary = s.newBoundary()
			bp := append(slices.Clip(p), b.Name)
			if b.Name == "" {
				s.r.report(CodeEmptyName, bp, "a branch has no name")
			}
			n.branches = append(n.branches, &BranchNode{name: b.Name, steps: s.steps_(b.Steps, p, bc)})
		}
	}
	return n
}

func (s *scope) subCall(sc *SubCall, p Path, c ctx) *CallNode {
	if sc.def == nil {
		s.r.report(CodeNoBody, p, "the call has no subworkflow")
		return &CallNode{}
	}
	sub := s.r.subworkflow(sc.def)
	n := &CallNode{name: sc.def.name, sub: sub}
	n.args = s.args(sc.args, p)
	for _, a := range n.args {
		if !slices.ContainsFunc(sc.def.params, func(v Var) bool { return v.Name() == a.name }) {
			s.r.report(CodeSubworkflowArgs, p, "subworkflow %q has no parameter %q", sc.def.name, a.name)
		}
	}
	for _, v := range sc.def.params {
		if _, hasDefault := sc.def.defaults[v.Name()]; hasDefault {
			continue
		}
		if _, ok := sc.args[v.Name()]; !ok {
			s.r.report(CodeSubworkflowArgs, p, "argument %q of subworkflow %q is missing", v.Name(), sc.def.name)
		}
	}
	n.result = s.result(sc.result, p, c)
	return n
}

func (s *scope) call(cs CallSpec, p Path, c ctx) *CallNode {
	n := &CallNode{kind: cs.Kind, name: cs.Name, resultType: cs.ResultType, waits: cs.Waits}
	switch cs.Kind {
	case CallRaw:
		if !strings.HasPrefix(cs.Name, "googleapis.") {
			s.r.report(CodeRawCallName, p, "wf.Call can call only googleapis methods, got %q", cs.Name)
		}
		s.r.ast.rawCalls = append(s.r.ast.rawCalls, slices.Clone(p))
	case CallStd, CallConnector:
		if cs.Name == "" {
			s.r.report(CodeEmptyName, p, "the call has no function name")
		}
	default:
		s.r.report(CodeUnsupportedCallKind, p, "unknown call kind %d", cs.Kind)
	}
	n.args = s.args(cs.Args, p)
	if cs.Params != nil {
		s.checkArgs(cs.Name, cs.Params, n.args, p)
	} else {
		for _, name := range cs.Required {
			if _, ok := cs.Args[name]; !ok {
				s.r.report(CodeCallArgs, p, "%s needs argument %q", cs.Name, name)
			}
		}
	}
	var result Var
	if cs.Result != nil {
		result = cs.Result.variable()
	}
	n.result = s.result(result, p, c)
	if n.result != "" && cs.ResultType != nil {
		s.results[n.result] = resultBinding{call: cs.Name, t: cs.ResultType}
	}
	return n
}

// blockingPrefixes are the functions that block an execution and therefore
// can be used only in call steps. The list comes from "Blocking calls" in the
// Workflows expression reference (checked on 2026-12-26).
var blockingPrefixes = []string{
	"events.await_callback",
	"experimental.executions.map",
	"experimental.executions.run",
	"googleapis.",
	"http.",
	"sys.log",
	"sys.sleep",
}

func isBlocking(name string) bool {
	for _, b := range blockingPrefixes {
		if name == b || (strings.HasSuffix(b, ".") && strings.HasPrefix(name, b)) {
			return true
		}
	}
	return false
}

func (s *scope) args(a Args, p Path) []argNode {
	out := make([]argNode, 0, len(a))
	for _, k := range sortedKeys(a) {
		out = append(out, argNode{name: k, value: s.value(a[k], p)})
	}
	return out
}

func (s *scope) result(v Var, p Path, c ctx) string {
	if v.d == nil {
		return ""
	}
	if !v.Bound() {
		s.r.report(CodeUnboundVar, p, "the result variable is not bound")
		return ""
	}
	s.assigned_(v, p, c)
	return v.Name()
}

// value converts and checks a value written in a definition.
func (s *scope) value(v any, p Path) Expr {
	e := toExpr(v)
	s.expr(e, p)
	return e
}

// expr checks an expression tree.
func (s *scope) expr(e Expr, p Path) {
	switch x := e.(type) {
	case badExpr:
		s.r.report(CodeInvalidValue, p, "value of type %T cannot be used in a definition", x.v)
	case Var:
		if !x.Bound() {
			s.r.report(CodeUnboundVar, p, "a variable is used before wf.Bind or without a name")
		}
	case listExpr:
		for _, i := range x.items {
			s.expr(i, p)
		}
	case mapExpr:
		for _, m := range x.entries {
			s.expr(m.val, p)
		}
	case strExpr:
		for _, part := range x.parts {
			switch pt := part.(type) {
			case paramExpr:
			case litExpr:
				if _, ok := pt.v.(string); !ok {
					s.r.report(CodeInvalidStr, p, "wf.Str accepts only strings and parameters")
				}
			default:
				s.r.report(CodeInvalidStr, p, "wf.Str accepts only strings and parameters")
			}
		}
	case rawExpr:
		s.r.ast.rawExprs = append(s.r.ast.rawExprs, slices.Clone(p))
	case fieldExpr, indexExpr:
		s.ref(e, p)
		s.checkLength(e, p)
	case unaryExpr, binaryExpr, funcExpr:
		s.exprTree(e, p)
		s.checkLength(e, p)
	}
}

// checkLength reports an expression longer than the Workflows limit.
func (s *scope) checkLength(e Expr, p Path) {
	if l := len(renderExprForLength(e)); l > maxExprLen {
		s.r.report(CodeExprTooLong, p, "an expression is %d characters long; the limit is %d", l, maxExprLen)
	}
}

func (s *scope) exprTree(e Expr, p Path) {
	switch x := e.(type) {
	case unaryExpr:
		s.expr(x.x, p)
	case binaryExpr:
		s.expr(x.l, p)
		s.expr(x.r, p)
	case funcExpr:
		for _, a := range x.args {
			s.expr(a, p)
		}
		if x.maxArgs >= 0 && len(x.args) > x.maxArgs {
			s.r.report(CodeCallArgs, p, "%s takes at most %d arguments, got %d", x.name, x.maxArgs, len(x.args))
		}
		if x.sub != nil {
			s.subExpr(x, p)
		} else if isBlocking(x.name) {
			s.r.report(CodeBlockingInExpr, p, "%s blocks the execution and can be used only in a call step", x.name)
		}
	}
}

// subExpr checks a subworkflow call in an expression and adds the subworkflow to the output.
func (s *scope) subExpr(f funcExpr, p Path) {
	s.r.subworkflow(f.sub)
	params := f.sub.params
	required := len(params)
	for required > 0 {
		if _, ok := f.sub.defaults[params[required-1].Name()]; !ok {
			break
		}
		required--
	}
	if n := len(f.args); n < required || n > len(params) {
		s.r.report(CodeSubworkflowArgs, p, "subworkflow %q takes %d to %d arguments, got %d", f.sub.name, required, len(params), n)
	}
}

// rootVar returns the variable at the root of a target such as v, v.f or v[0].
func rootVar(e Expr) Var {
	for {
		switch x := e.(type) {
		case Var:
			return x
		case fieldExpr:
			e = x.x
		case indexExpr:
			e = x.x
		default:
			return Var{}
		}
	}
}

func isTarget(e Expr) bool {
	switch x := e.(type) {
	case Var:
		return true
	case fieldExpr:
		return isTarget(x.x)
	case indexExpr:
		return isTarget(x.x)
	}
	return false
}
