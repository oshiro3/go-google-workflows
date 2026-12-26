package workflows

import (
	"fmt"
	"reflect"
	"unicode"
	"unicode/utf8"
)

// Kind is the kind of value a variable or parameter holds.
// KindAny means the kind is not decided.
type Kind int

const (
	KindAny Kind = iota
	KindBool
	KindInt
	KindDouble
	KindString
	KindList
	KindMap
)

func (k Kind) String() string {
	switch k {
	case KindBool:
		return "bool"
	case KindInt:
		return "int"
	case KindDouble:
		return "double"
	case KindString:
		return "string"
	case KindList:
		return "list"
	case KindMap:
		return "map"
	default:
		return "any"
	}
}

type varData struct {
	name string
	kind Kind
}

// Var is a reference to a runtime variable of a workflow.
//
// The zero Var is not bound to a name. Using it in a definition is reported
// by Resolve. Create variables with NewVar, with the callbacks of For, Except
// and Subworkflow, or declare them as struct fields and call Bind.
type Var struct {
	d *varData
}

// Typed variables. Each one behaves as Var and also records its kind.
type (
	VarBool   struct{ Var }
	VarInt    struct{ Var }
	VarDouble struct{ Var }
	VarString struct{ Var }
	VarList   struct{ Var }
	VarMap    struct{ Var }
	VarAny    struct{ Var }
)

// NewVar returns a variable with the given name and no kind.
func NewVar(name string) Var {
	return Var{d: &varData{name: name}}
}

func newKindVar(name string, k Kind) Var {
	return Var{d: &varData{name: name, kind: k}}
}

// Name returns the variable name, or "" when the variable is not bound.
func (v Var) Name() string {
	if v.d == nil {
		return ""
	}
	return v.d.name
}

// Kind returns the kind of the variable.
func (v Var) Kind() Kind {
	if v.d == nil {
		return KindAny
	}
	return v.d.kind
}

// Bound reports whether the variable has a name.
func (v Var) Bound() bool { return v.d != nil && v.d.name != "" }

// Field returns the expression v.name.
func (v Var) Field(name string) Ref { return fieldExpr{x: v, name: name} }

// Index returns the expression v[i].
func (v Var) Index(i any) Ref { return indexExpr{x: v, i: toExpr(i)} }

func (Var) exprNode() {}

// Variable lets every typed variable be used where a Var is expected.
type Variable interface {
	variable() Var
}

func (v Var) variable() Var { return v }

var varKinds = map[reflect.Type]Kind{
	reflect.TypeFor[Var]():       KindAny,
	reflect.TypeFor[VarAny]():    KindAny,
	reflect.TypeFor[VarBool]():   KindBool,
	reflect.TypeFor[VarInt]():    KindInt,
	reflect.TypeFor[VarDouble](): KindDouble,
	reflect.TypeFor[VarString](): KindString,
	reflect.TypeFor[VarList]():   KindList,
	reflect.TypeFor[VarMap]():    KindMap,
}

// Bind names the variable fields of the struct that ptr points to.
//
// The name of a field is the field name with its first letter in lower case,
// or the value of the tag `wf:"name"`. Fields that are not variables are
// ignored. Bind panics if ptr is not a pointer to a struct; that is a
// programming error, not an error in the definition.
func Bind(ptr any) {
	rv := reflect.ValueOf(ptr)
	if rv.Kind() != reflect.Pointer || rv.Elem().Kind() != reflect.Struct {
		panic(fmt.Sprintf("wf.Bind: want a pointer to a struct, got %T", ptr))
	}
	s := rv.Elem()
	for i := range s.NumField() {
		f := s.Type().Field(i)
		k, ok := varKinds[f.Type]
		if !ok || !f.IsExported() {
			continue
		}
		name := f.Tag.Get("wf")
		if name == "" {
			name = lowerFirst(f.Name)
		}
		v := newKindVar(name, k)
		fv := s.Field(i)
		if f.Type == reflect.TypeFor[Var]() {
			fv.Set(reflect.ValueOf(v))
		} else {
			fv.Field(0).Set(reflect.ValueOf(v))
		}
	}
}

func lowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToLower(r)) + s[n:]
}
