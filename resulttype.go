package workflows

import "fmt"

// resultBinding records that a variable holds the result of a call whose result type is known.
type resultBinding struct {
	call string
	t    *Type
}

// selector is one step of a path from a variable: a field or an index.
type selector struct {
	field string
	index Expr // nil for a field
}

// refUse is a field or index path from a variable, such as res.messageIds[0].
type refUse struct {
	root string
	sels []selector
	p    Path
}

// write records an assignment to a variable of the subworkflow.
func (s *scope) write(name string) {
	if name != "" {
		s.writes[name]++
	}
}

// ref checks a field or index expression and records it as a path from its root variable.
func (s *scope) ref(e Expr, p Path) {
	var sels []selector
	for {
		switch x := e.(type) {
		case fieldExpr:
			sels = append(sels, selector{field: x.name})
			e = x.x
			continue
		case indexExpr:
			sels = append(sels, selector{index: x.i})
			s.expr(x.i, p)
			e = x.x
			continue
		}
		break
	}
	s.expr(e, p)
	v, ok := e.(Var)
	if !ok || !v.Bound() {
		return
	}
	for i, j := 0, len(sels)-1; i < j; i, j = i+1, j-1 {
		sels[i], sels[j] = sels[j], sels[i]
	}
	s.uses = append(s.uses, refUse{root: v.Name(), sels: sels, p: p})
}

// checkResultPaths checks the paths from variables that hold a call result
// against the result type. A variable that is also assigned elsewhere is not
// checked, and neither is anything past a value of kind any, a map with free
// keys, or an index that is not a literal.
func (s *scope) checkResultPaths() {
	for _, u := range s.uses {
		b, ok := s.results[u.root]
		if !ok || s.writes[u.root] != 1 {
			continue
		}
		s.checkPath(u, b)
	}
}

func (s *scope) checkPath(u refUse, b resultBinding) {
	t := b.t
	where := u.root
	for _, sel := range u.sels {
		if t == nil || t.Kind == KindAny {
			return
		}
		name := sel.field
		if sel.index != nil {
			lit, _ := sel.index.(litExpr)
			switch t.Kind {
			case KindList:
				t = t.Elem
				if lit.v != nil {
					where += fmt.Sprintf("[%v]", lit.v)
				} else {
					where += "[...]"
				}
				continue
			case KindMap:
				key, ok := lit.v.(string)
				if !ok {
					return // the key is known only at run time
				}
				name = key
			default:
				s.r.report(CodeKindMismatch, u.p, "%s is %s and cannot be indexed (the result of %s)", where, t.Kind, b.call)
				return
			}
		}
		if t.Kind != KindMap {
			s.r.report(CodeKindMismatch, u.p, "%s is %s and has no field %q (the result of %s)", where, t.Kind, name, b.call)
			return
		}
		if !t.isObject() {
			return // a map with free keys
		}
		f := t.field(name)
		if f == nil {
			s.r.report(CodeUnknownField, u.p, "%s has no field %q (the result of %s)", where, name, b.call)
			return
		}
		t = f.Type
		where += "." + name
	}
}
