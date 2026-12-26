package workflows

import "slices"

// ResolvedAST is a workflow that passed Resolve. It cannot be modified.
// Read it with its methods and Walk.
type ResolvedAST struct {
	comment  string
	subs     []*SubworkflowNode
	rawExprs []Path
	rawCalls []Path
}

// Path is a position in a workflow: the subworkflow name followed by the step names.
type Path []string

// Subworkflows returns main and the referenced subworkflows in output order.
func (a *ResolvedAST) Subworkflows() []*SubworkflowNode { return slices.Clone(a.subs) }

// RawExprs returns the positions of RawExpr, which are not checked.
func (a *ResolvedAST) RawExprs() []Path { return slices.Clone(a.rawExprs) }

// RawCalls returns the positions of Call, whose method and arguments are not checked.
func (a *ResolvedAST) RawCalls() []Path { return slices.Clone(a.rawCalls) }

// Node is a node of the ResolvedAST. The concrete types are the *...Node types of this package.
type Node interface {
	node()
}

// SubworkflowNode is main or a subworkflow.
type SubworkflowNode struct {
	name    string
	comment string
	params  []string
	// defaults holds the default values of the parameters that have one.
	defaults map[string]Expr
	steps    []*StepNode
}

func (n *SubworkflowNode) Name() string       { return n.name }
func (n *SubworkflowNode) Params() []string   { return slices.Clone(n.params) }
func (n *SubworkflowNode) Steps() []*StepNode { return slices.Clone(n.steps) }

// HasDefault reports whether the parameter has a default value.
func (n *SubworkflowNode) HasDefault(param string) bool {
	_, ok := n.defaults[param]
	return ok
}

// StepNode is a step.
type StepNode struct {
	name    string
	comment string
	labels  []string
	next    string
	body    Node
}

func (n *StepNode) Name() string     { return n.name }
func (n *StepNode) Labels() []string { return slices.Clone(n.labels) }
func (n *StepNode) Next() string     { return n.next }

// Body returns the body: one of *AssignNode, *CallNode, *SwitchNode, *ForNode,
// *ParallelNode, *TryNode, *ReturnNode, *RaiseNode, *JumpNode and *StepsNode.
func (n *StepNode) Body() Node { return n.body }

type assignRowNode struct {
	comment string
	target  Expr
	value   Expr
}

// AssignNode is the body of an assign step.
type AssignNode struct{ rows []assignRowNode }

// Targets returns the root variable names of the assign targets.
func (n *AssignNode) Targets() []string {
	out := make([]string, len(n.rows))
	for i, r := range n.rows {
		out[i] = rootVar(r.target).Name()
	}
	return out
}

type argNode struct {
	name  string
	value Expr
}

// CallNode is the body of a call step.
type CallNode struct {
	kind   CallKind // 0 for a subworkflow call
	name   string
	args   []argNode
	result string
	sub    *SubworkflowNode
	// resultType and waits come from a connector definition.
	resultType *Type
	waits      bool
}

// Kind returns the kind of the callee. It is 0 for a subworkflow.
func (n *CallNode) Kind() CallKind { return n.kind }
func (n *CallNode) Name() string   { return n.name }

// Waits reports whether a connector call waits for a long-running operation to finish.
func (n *CallNode) Waits() bool    { return n.waits }
func (n *CallNode) Result() string { return n.result }

// Subworkflow returns the called subworkflow, or nil when the callee is not a subworkflow.
func (n *CallNode) Subworkflow() *SubworkflowNode { return n.sub }

// ConditionNode is one condition of a switch step.
type ConditionNode struct {
	comment string
	cond    Expr
	next    string
	steps   []*StepNode
	assign  *AssignNode
	ret     *ReturnNode
	raise   *RaiseNode
}

func (n *ConditionNode) Next() string { return n.next }

// SwitchNode is the body of a switch step.
type SwitchNode struct {
	conds []*ConditionNode
	next  string
}

func (n *SwitchNode) Conditions() []*ConditionNode { return slices.Clone(n.conds) }

// ForNode is the body of a for step, or the for of a parallel step.
type ForNode struct {
	value, index string
	in           Expr
	from, to     Expr
	isRange      bool
	steps        []*StepNode
}

func (n *ForNode) Value() string { return n.value }
func (n *ForNode) Index() string { return n.index }

// BranchNode is one branch of a parallel step.
type BranchNode struct {
	name  string
	steps []*StepNode
}

func (n *BranchNode) Name() string { return n.name }

// ParallelNode is the body of a parallel step.
type ParallelNode struct {
	shared   []string
	policy   string
	limit    Expr
	branches []*BranchNode
	loop     *ForNode
}

func (n *ParallelNode) Shared() []string { return slices.Clone(n.shared) }

type backoffNode struct {
	initialDelay, maxDelay, multiplier Expr
}

type retryNode struct {
	policy     Expr
	predicate  Expr
	predSub    *SubworkflowNode
	maxRetries Expr
	backoff    *backoffNode
}

// ExceptNode is the except part of a try step.
type ExceptNode struct {
	as    string
	steps []*StepNode
}

func (n *ExceptNode) As() string { return n.as }

// TryNode is the body of a try step.
type TryNode struct {
	steps  []*StepNode
	call   *CallNode // set instead of steps when a single call is written directly under try
	retry  *retryNode
	except *ExceptNode
}

// HasRetry reports whether the try step has a retry policy.
func (n *TryNode) HasRetry() bool { return n.retry != nil }

// ReturnNode is the body of a return step.
type ReturnNode struct{ value Expr }

// RaiseNode is the body of a raise step.
type RaiseNode struct{ value Expr }

// JumpNode is the body of a step that only has next.
type JumpNode struct{ to string }

func (n *JumpNode) To() string { return n.to }

// StepsNode is the body of a step that has nested steps.
type StepsNode struct{ steps []*StepNode }

func (*SubworkflowNode) node() {}
func (*StepNode) node()        {}
func (*AssignNode) node()      {}
func (*CallNode) node()        {}
func (*ConditionNode) node()   {}
func (*SwitchNode) node()      {}
func (*ForNode) node()         {}
func (*BranchNode) node()      {}
func (*ParallelNode) node()    {}
func (*ExceptNode) node()      {}
func (*TryNode) node()         {}
func (*ReturnNode) node()      {}
func (*RaiseNode) node()       {}
func (*JumpNode) node()        {}
func (*StepsNode) node()       {}

// Walk calls fn for every node in definition order. ancestors holds the
// nodes from the subworkflow down to the parent of n. If fn returns false,
// the children of n are skipped.
func (a *ResolvedAST) Walk(fn func(n Node, ancestors []Node) bool) {
	for _, s := range a.subs {
		walk(s, nil, fn)
	}
}

func walk(n Node, anc []Node, fn func(Node, []Node) bool) {
	if !fn(n, slices.Clip(anc)) {
		return
	}
	anc = append(anc, n)
	steps := func(ss []*StepNode) {
		for _, s := range ss {
			walk(s, anc, fn)
		}
	}
	switch x := n.(type) {
	case *SubworkflowNode:
		steps(x.steps)
	case *StepNode:
		walk(x.body, anc, fn)
	case *SwitchNode:
		for _, c := range x.conds {
			walk(c, anc, fn)
		}
	case *ConditionNode:
		steps(x.steps)
		if x.assign != nil {
			walk(x.assign, anc, fn)
		}
		if x.ret != nil {
			walk(x.ret, anc, fn)
		}
		if x.raise != nil {
			walk(x.raise, anc, fn)
		}
	case *ForNode:
		steps(x.steps)
	case *ParallelNode:
		for _, b := range x.branches {
			walk(b, anc, fn)
		}
		if x.loop != nil {
			walk(x.loop, anc, fn)
		}
	case *BranchNode:
		steps(x.steps)
	case *TryNode:
		if x.call != nil {
			walk(x.call, anc, fn)
		}
		steps(x.steps)
		if x.except != nil {
			walk(x.except, anc, fn)
		}
	case *ExceptNode:
		steps(x.steps)
	case *StepsNode:
		steps(x.steps)
	}
}
