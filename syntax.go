package workflows

// Workflow is a whole workflow: main and the subworkflows reachable from it.
type Workflow struct {
	// Comment is written at the head of the file.
	Comment string
	Main    *SubworkflowDef
}

// Steps is a list of steps. It is also a step body (nested steps).
type Steps []Step

// Step is one named step.
type Step struct {
	Name    string
	Comment string
	// Labels are marks for the user's own checks. They are kept in the
	// ResolvedAST and are not written to YAML.
	Labels []string
	Do     Body
	// Next is the jump after an assign or call step.
	Next string
}

// Jump targets that are not step names.
const (
	End      = "end"
	Break    = "break"
	Continue = "continue"
)

// Body is the body of a step. The bodies defined in this package, and the
// call structs of packages std and connectors, implement it.
type Body interface {
	StepBody()
}

// AssignRow is one row of an assign step.
type AssignRow struct {
	Target  any
	Value   any
	Comment string
}

// Set returns an assign row without a comment.
func Set(target, value any) AssignRow { return AssignRow{Target: target, Value: value} }

// Assign is the body of an assign step.
type Assign []AssignRow

// Condition is one condition of a switch step.
// Exactly one of Next, Steps, Assign, Return and Raise is used.
type Condition struct {
	Comment string
	If      any
	Next    string
	Steps   Steps
	Assign  Assign
	Return  *Return
	Raise   *Raise
}

// Switch is the body of a switch step. Next is the jump when no condition matches.
type Switch struct {
	Conditions []Condition
	Next       string
}

// Return is the body of a return step. A zero Return writes return: null.
type Return struct{ Value any }

// Raise is the body of a raise step.
type Raise struct{ Value any }

// Jump is the body of a step that only has next.
type Jump struct{ To string }

// ForLoop is the body of a for step. Create it with For, For.Index or For.Range.
type ForLoop struct {
	value    Var
	index    Var
	in       Expr
	from, to Expr
	isRange  bool
	steps    Steps
}

type forFunc func(value string, in any, body func(value Var) Steps) *ForLoop

// For returns a for loop over in. The loop variable is passed to body.
// Use For.Index to also get the index, and For.Range to loop over a range.
var For forFunc = func(value string, in any, body func(Var) Steps) *ForLoop {
	v := NewVar(value)
	return &ForLoop{value: v, in: toExpr(in), steps: body(v)}
}

// Index returns a for loop over in with an index variable. The index starts
// at 0 and has KindInt.
func (forFunc) Index(value, index string, in any, body func(value, index Var) Steps) *ForLoop {
	v, i := NewVar(value), newKindVar(index, KindInt)
	return &ForLoop{value: v, index: i, in: toExpr(in), steps: body(v, i)}
}

// Range returns a for loop over the range from..to, both ends included.
func (forFunc) Range(value string, from, to any, body func(value Var) Steps) *ForLoop {
	v := NewVar(value)
	return &ForLoop{value: v, from: toExpr(from), to: toExpr(to), isRange: true, steps: body(v)}
}

// ExceptClause is the except part of a try step. Create it with Except.
type ExceptClause struct {
	as    Var
	steps Steps
}

// Except returns an except clause. The error variable is passed to body.
func Except(as string, body func(e Var) Steps) *ExceptClause {
	v := NewVar(as)
	return &ExceptClause{as: v, steps: body(v)}
}

// Backoff is the backoff of a retry policy.
type Backoff struct {
	InitialDelay any
	MaxDelay     any
	Multiplier   any
}

// Retry is the retry part of a try step.
// Either Policy (such as RawExpr("http.default_retry")) or the other fields are used.
type Retry struct {
	Policy any
	// Predicate is an expression or a *SubworkflowDef.
	Predicate  any
	MaxRetries any
	Backoff    *Backoff
}

// Try is the body of a try step. Set exactly one of Steps and Call:
// Call writes a single call directly under try, without steps.
type Try struct {
	Steps  Steps
	Call   Caller
	Retry  *Retry
	Except *ExceptClause
}

// Vars is a list of variables, such as the shared variables of a parallel step.
type Vars []Variable

// Branch is one branch of a parallel step.
type Branch struct {
	Name  string
	Steps Steps
}

// Parallel is the body of a parallel step. Exactly one of Branches and For is used.
type Parallel struct {
	Shared           Vars
	ExceptionPolicy  string
	ConcurrencyLimit any
	Branches         []Branch
	For              *ForLoop
}

// Args are the arguments of a call.
type Args = map[string]any

// SubworkflowDef is a subworkflow. Create it with Subworkflow.
type SubworkflowDef struct {
	name    string
	comment string
	params  []Var
	// defaults holds the default value of each parameter declared with ParamDefault.
	defaults map[string]any
	steps    Steps
}

// Subworkflow returns a subworkflow. body receives the subworkflow itself,
// to declare parameters with self.Param and to call itself with self.Call.
func Subworkflow(name string, body func(self *SubworkflowDef) Steps) *SubworkflowDef {
	s := &SubworkflowDef{name: name}
	s.steps = body(s)
	return s
}

// Name returns the name of the subworkflow.
func (s *SubworkflowDef) Name() string { return s.name }

// Comment sets the comment written before the subworkflow and returns s.
func (s *SubworkflowDef) Comment(c string) *SubworkflowDef {
	s.comment = c
	return s
}

// Param declares a parameter and returns its variable.
func (s *SubworkflowDef) Param(name string) Var {
	v := NewVar(name)
	s.params = append(s.params, v)
	return v
}

// ParamDefault declares a parameter with a default value and returns its variable.
// The default is used when a call does not pass the parameter.
// The default must be a literal: null, a boolean, a number, a string, or a list or map of literals.
func (s *SubworkflowDef) ParamDefault(name string, value any) Var {
	v := s.Param(name)
	if s.defaults == nil {
		s.defaults = map[string]any{}
	}
	s.defaults[name] = value
	return v
}

// Expr returns a call of the subworkflow inside an expression, such as
// ${name_message("Ada", "Lovelace")}. The arguments are positional, in the
// order the parameters were declared. Parameters with a default can be left
// out from the end.
func (s *SubworkflowDef) Expr(args ...any) Expr {
	f := Func(s.name, args...).(funcExpr)
	f.sub = s
	return f
}

// Call returns a call step body that calls the subworkflow.
func (s *SubworkflowDef) Call(args Args) *SubCall {
	return &SubCall{def: s, args: args}
}

// SubCall is a call of a subworkflow. Create it with SubworkflowDef.Call.
type SubCall struct {
	def    *SubworkflowDef
	args   Args
	result Var
}

// Result sets the variable that receives the return value and returns c.
func (c *SubCall) Result(v Variable) *SubCall {
	c.result = v.variable()
	return c
}

// CallKind is the kind of the callee of a call step.
type CallKind int

const (
	CallStd       CallKind = iota + 1 // standard library function
	CallConnector                     // connector method with a known structure
	CallRaw                           // googleapis method without a known structure
)

// CallSpec describes a call step to a function or a connector method.
// Packages std and connectors build it from their call structs.
type CallSpec struct {
	Kind   CallKind
	Name   string
	Args   Args
	Result Variable // nil when the result is not stored
	// Required lists the arguments that the call must have.
	Required []string
	// Params describes the arguments of a connector call as an object Type.
	// When set, the arguments are checked against it and Required is not used.
	Params *Type
	// ResultType describes the result of a connector call. Nil means unknown.
	ResultType *Type
	// Waits reports whether the connector call waits for a long-running operation to finish.
	Waits bool
}

// Caller is a step body that calls a function or a connector method.
type Caller interface {
	Body
	CallSpec() CallSpec
}

// Call calls a googleapis method that has no structure in package connectors yet.
// The method name and the arguments are not checked.
type Call struct {
	Name   string
	Args   Args
	Result Variable
}

// CallSpec implements Caller.
func (c Call) CallSpec() CallSpec {
	return CallSpec{Kind: CallRaw, Name: c.Name, Args: c.Args, Result: c.Result}
}

func (Steps) StepBody()    {}
func (Assign) StepBody()   {}
func (Switch) StepBody()   {}
func (Return) StepBody()   {}
func (Raise) StepBody()    {}
func (Jump) StepBody()     {}
func (*ForLoop) StepBody() {}
func (Try) StepBody()      {}
func (Parallel) StepBody() {}
func (*SubCall) StepBody() {}
func (Call) StepBody()     {}
