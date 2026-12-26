package workflows

import (
	"fmt"
	"slices"
	"strings"
)

// checkArgs checks the arguments of a connector call against params, an object Type.
func (s *scope) checkArgs(name string, params *Type, args []argNode, p Path) {
	given := map[string]Expr{}
	for _, a := range args {
		given[a.name] = a.value
	}
	for _, f := range params.Fields {
		if _, ok := given[f.Name]; !ok && f.Required {
			s.r.report(CodeCallArgs, p, "%s needs argument %q", name, f.Name)
		}
	}
	for _, a := range args {
		f := params.field(a.name)
		if f == nil {
			s.r.report(CodeUnknownField, p, "%s has no argument %q", name, a.name)
			continue
		}
		s.checkType(a.value, f.Type, a.name, p)
	}
}

// checkType checks a value against t. Only what is known before the
// execution is checked: Go literals, list and map literals, and variables
// and parameters with a kind. Other expressions are not checked.
// where names the position in the value, such as body.messages[0].data.
func (s *scope) checkType(e Expr, t *Type, where string, p Path) {
	if t == nil || t.Kind == KindAny {
		return
	}
	switch x := e.(type) {
	case listExpr:
		if t.Kind != KindList {
			s.mismatch(where, t, KindList, p)
			return
		}
		for i, it := range x.items {
			s.checkType(it, t.Elem, fmt.Sprintf("%s[%d]", where, i), p)
		}
	case mapExpr:
		if t.Kind != KindMap {
			s.mismatch(where, t, KindMap, p)
			return
		}
		if !t.isObject() {
			for _, en := range x.entries {
				s.checkType(en.val, t.Elem, where+"."+en.key, p)
			}
			return
		}
		keys := map[string]bool{}
		for _, en := range x.entries {
			keys[en.key] = true
			f := t.field(en.key)
			if f == nil {
				s.r.report(CodeUnknownField, p, "%s has no field %q", where, en.key)
				continue
			}
			s.checkType(en.val, f.Type, where+"."+en.key, p)
		}
		for _, f := range t.Fields {
			if f.Required && !keys[f.Name] {
				s.r.report(CodeCallArgs, p, "%s needs field %q", where, f.Name)
			}
		}
	case litExpr:
		if x.v == nil {
			return // null is accepted for any field
		}
		k, _ := literalKind(x)
		if !kindFits(k, t.Kind) {
			s.mismatch(where, t, k, p)
			return
		}
		if str, ok := x.v.(string); ok && len(t.Enum) > 0 && !slices.Contains(t.Enum, str) {
			s.r.report(CodeKindMismatch, p, "%s must be one of %s, got %q", where, strings.Join(t.Enum, ", "), str)
		}
	case strExpr:
		if !kindFits(KindString, t.Kind) {
			s.mismatch(where, t, KindString, p)
		}
	case Var:
		if k := x.Kind(); k != KindAny && !kindFits(k, t.Kind) {
			s.mismatch(where, t, k, p)
		}
	case paramExpr:
		if x.kind != KindAny && !kindFits(x.kind, t.Kind) {
			s.mismatch(where, t, x.kind, p)
		}
	}
}

func (s *scope) mismatch(where string, t *Type, got Kind, p Path) {
	s.r.report(CodeKindMismatch, p, "%s must be %s, got %s", where, t.Kind, got)
}

// kindFits reports whether a value of kind got can be used where want is expected.
// An integer can be used where a double is expected.
func kindFits(got, want Kind) bool {
	return got == want || want == KindAny || (got == KindInt && want == KindDouble)
}
