package workflows

import (
	"cmp"
	"slices"
)

// Expr is a Workflows expression built as a tree of Go values.
// Var and the typed variables are also expressions.
type Expr interface {
	exprNode()
}

// List and Map are written in definitions as literal values.
type (
	List = []any
	Map  = map[string]any
)

type litExpr struct{ v any } // nil, bool, int64, float64 or string

type listExpr struct{ items []Expr }

type mapEntry struct {
	key string
	val Expr
}

type mapExpr struct{ entries []mapEntry } // sorted by key

type fieldExpr struct {
	x    Expr
	name string
}

type indexExpr struct {
	x Expr
	i Expr
}

type unaryExpr struct {
	op string
	x  Expr
}

type binaryExpr struct {
	op   string
	l, r Expr
}

type funcExpr struct {
	name string
	args []Expr
	sub  *SubworkflowDef // set when the function is a subworkflow
	// maxArgs is the largest number of arguments, or -1 when it is not checked.
	maxArgs int
}

type paramExpr struct {
	name string
	kind Kind
}

type strExpr struct{ parts []Expr } // string literals and parameters

type rawExpr struct{ text string }

// badExpr holds a Go value that cannot be used in a definition.
// Resolve reports it.
type badExpr struct{ v any }

func (litExpr) exprNode()     {}
func (listExpr) exprNode()    {}
func (mapExpr) exprNode()     {}
func (fieldExpr) exprNode()   {}
func (indexExpr) exprNode()   {}
func (unaryExpr) exprNode()   {}
func (binaryExpr) exprNode()  {}
func (funcExpr) exprNode()    {}
func (paramExpr) exprNode()   {}
func (strExpr) exprNode()     {}
func (rawExpr) exprNode()     {}
func (builtinExpr) exprNode() {}
func (badExpr) exprNode()     {}

// Ref is a field or an index of a value, such as v.runs[0].name.
// It can be followed by more fields and indexes, and used as an assign target.
type Ref interface {
	Expr
	Field(name string) Ref
	Index(i any) Ref
}

func (f fieldExpr) Field(name string) Ref { return fieldExpr{x: f, name: name} }
func (f fieldExpr) Index(i any) Ref       { return indexExpr{x: f, i: toExpr(i)} }
func (x indexExpr) Field(name string) Ref { return fieldExpr{x: x, name: name} }
func (x indexExpr) Index(i any) Ref       { return indexExpr{x: x, i: toExpr(i)} }

// Field returns the expression x.name.
func Field(x any, name string) Ref { return fieldExpr{x: toExpr(x), name: name} }

// Index returns the expression x[i].
func Index(x, i any) Ref { return indexExpr{x: toExpr(x), i: toExpr(i)} }

// Param returns a parameter: a value filled from outside the workflow,
// for example by a template engine. Its kind is not decided.
func Param(name string) Expr { return paramExpr{name: name} }

// Parameters with a decided kind.
func ParamBool(name string) Expr   { return paramExpr{name: name, kind: KindBool} }
func ParamInt(name string) Expr    { return paramExpr{name: name, kind: KindInt} }
func ParamDouble(name string) Expr { return paramExpr{name: name, kind: KindDouble} }
func ParamString(name string) Expr { return paramExpr{name: name, kind: KindString} }
func ParamList(name string) Expr   { return paramExpr{name: name, kind: KindList} }
func ParamMap(name string) Expr    { return paramExpr{name: name, kind: KindMap} }

// Str returns a string made of string literals and parameters, such as
// Str("projects/", Param("project_id")). Other parts are reported by Resolve.
func Str(parts ...any) Expr {
	s := strExpr{parts: make([]Expr, len(parts))}
	for i, p := range parts {
		s.parts[i] = toExpr(p)
	}
	return s
}

// RawExpr returns an expression written as text, without the surrounding ${}.
// It is not checked. Use it only for notation that the expression tree cannot express.
func RawExpr(text string) Expr { return rawExpr{text: text} }

// builtinExpr is the name of a value that Workflows defines, such as http.default_retry.
type builtinExpr struct{ name string }

// Builtin returns the name of a value that Workflows defines, such as
// http.default_retry. Package std uses it to define those values.
func Builtin(name string) Expr { return builtinExpr{name: name} }

// Func returns a call of the named function in an expression.
// Package std uses it to define the standard library functions.
func Func(name string, args ...any) Expr {
	return FuncMax(name, -1, args...)
}

// FuncMax is Func for a function that takes at most maxArgs arguments.
// Resolve reports a call-args violation when more arguments are given.
// Package std uses it for functions with optional arguments.
func FuncMax(name string, maxArgs int, args ...any) Expr {
	f := funcExpr{name: name, args: make([]Expr, len(args)), maxArgs: maxArgs}
	for i, a := range args {
		f.args[i] = toExpr(a)
	}
	return f
}

func bin(op string, l, r any) Expr { return binaryExpr{op: op, l: toExpr(l), r: toExpr(r)} }

func fold(op string, a, b any, rest []any) Expr {
	e := bin(op, a, b)
	for _, x := range rest {
		e = bin(op, e, x)
	}
	return e
}

// Operators. The 17 operators of Workflows expressions.
func Add(a, b any, rest ...any) Expr { return fold("+", a, b, rest) }
func Sub(a, b any) Expr              { return bin("-", a, b) }
func Mul(a, b any, rest ...any) Expr { return fold("*", a, b, rest) }
func Div(a, b any) Expr              { return bin("/", a, b) }
func Mod(a, b any) Expr              { return bin("%", a, b) }
func FloorDiv(a, b any) Expr         { return bin("//", a, b) }
func Eq(a, b any) Expr               { return bin("==", a, b) }
func Ne(a, b any) Expr               { return bin("!=", a, b) }
func Lt(a, b any) Expr               { return bin("<", a, b) }
func Gt(a, b any) Expr               { return bin(">", a, b) }
func Le(a, b any) Expr               { return bin("<=", a, b) }
func Ge(a, b any) Expr               { return bin(">=", a, b) }
func And(a, b any, rest ...any) Expr { return fold("and", a, b, rest) }
func Or(a, b any, rest ...any) Expr  { return fold("or", a, b, rest) }
func In(a, b any) Expr               { return bin("in", a, b) }
func Not(x any) Expr                 { return unaryExpr{op: "not", x: toExpr(x)} }
func Neg(x any) Expr                 { return unaryExpr{op: "-", x: toExpr(x)} }

// toExpr converts a Go value written in a definition to an expression node.
func toExpr(v any) Expr {
	switch x := v.(type) {
	case nil:
		return litExpr{}
	case Variable:
		return x.variable()
	case Expr:
		return x
	case bool:
		return litExpr{v: x}
	case string:
		return litExpr{v: x}
	case int:
		return litExpr{v: int64(x)}
	case int8:
		return litExpr{v: int64(x)}
	case int16:
		return litExpr{v: int64(x)}
	case int32:
		return litExpr{v: int64(x)}
	case int64:
		return litExpr{v: x}
	case uint8:
		return litExpr{v: int64(x)}
	case uint16:
		return litExpr{v: int64(x)}
	case uint32:
		return litExpr{v: int64(x)}
	case float32:
		return litExpr{v: float64(x)}
	case float64:
		return litExpr{v: x}
	case []any:
		l := listExpr{items: make([]Expr, len(x))}
		for i, e := range x {
			l.items[i] = toExpr(e)
		}
		return l
	case []string:
		l := listExpr{items: make([]Expr, len(x))}
		for i, e := range x {
			l.items[i] = litExpr{v: e}
		}
		return l
	case map[string]any:
		m := mapExpr{entries: make([]mapEntry, 0, len(x))}
		for k, e := range x {
			m.entries = append(m.entries, mapEntry{key: k, val: toExpr(e)})
		}
		slices.SortFunc(m.entries, func(a, b mapEntry) int { return cmp.Compare(a.key, b.key) })
		return m
	default:
		return badExpr{v: v}
	}
}

// literalKind returns the kind of a Go literal value, and false for
// expressions whose kind is not known.
func literalKind(e Expr) (Kind, bool) {
	switch x := e.(type) {
	case litExpr:
		switch x.v.(type) {
		case bool:
			return KindBool, true
		case int64:
			return KindInt, true
		case float64:
			return KindDouble, true
		case string:
			return KindString, true
		}
	case listExpr:
		return KindList, true
	case mapExpr:
		return KindMap, true
	case strExpr:
		return KindString, true
	}
	return KindAny, false
}
