package std

import wf "github.com/oshiro3/go-google-workflows"

// Expression helpers, from
// https://docs.cloud.google.com/workflows/docs/reference/stdlib/expression-helpers
// (checked on 2026-12-26). The in helper is the operator wf.In.

// Double returns double(x): x, a string or an integer, as a double.
func Double(x any) wf.Expr { return wf.Func("double", x) }

// Int returns int(x): x, a string or a double, as an integer.
func Int(x any) wf.Expr { return wf.Func("int", x) }

// String returns string(x): x, an integer, a double or a boolean, as a string.
func String(x any) wf.Expr { return wf.Func("string", x) }

// Keys returns keys(m): the keys of the map m as a list.
func Keys(m any) wf.Expr { return wf.Func("keys", m) }

// Len returns len(x): the length of a string, list or map.
func Len(x any) wf.Expr { return wf.Func("len", x) }

// Default returns default(val, defaultVal): val if it is not null, otherwise defaultVal.
func Default(val, defaultVal any) wf.Expr { return wf.Func("default", val, defaultVal) }

// If returns if(condition, ifTrue, ifFalse).
func If(condition, ifTrue, ifFalse any) wf.Expr {
	return wf.Func("if", condition, ifTrue, ifFalse)
}

// GetType returns get_type(x): a string naming the data type of x.
func GetType(x any) wf.Expr { return wf.Func("get_type", x) }

// put adds an argument that the call struct sets. A nil field is left out.
func put(args wf.Args, name string, v any) {
	if v != nil {
		args[name] = v
	}
}
