package workflows

import (
	"testing"
)

// These tests are the specification of how expressions are written with
// parentheses. The operator order comes from the "Order of operations" table
// of the Workflows data types reference
// (https://docs.cloud.google.com/workflows/docs/reference/syntax/datatypes,
// checked on 2026-12-26). The reference does not state how operators of the
// same precedence group, so the writer never relies on it.

func text(x Expr) string {
	e := &emitter{rules: yamlRules{}}
	return e.exprText(x)
}

// officialOrder restates the reference table from the loosest to the tightest
// binary operators, independently of the table in emit.go.
var officialOrder = [][]string{
	{"or"},
	{"and"},
	{"<", "<=", ">=", ">", "==", "!=", "in"},
	{"+", "-"},
	{"*", "/", "//", "%"},
}

// TestBinaryOperandParentheses checks every pair of binary operators, with the
// inner operator on either side of the outer one. An operand gets parentheses
// when it binds more loosely than the operator, or as loosely.
func TestBinaryOperandParentheses(t *testing.T) {
	a, b, c := NewVar("a"), NewVar("b"), NewVar("c")
	for outerLevel, outers := range officialOrder {
		for innerLevel, inners := range officialOrder {
			for _, outer := range outers {
				for _, inner := range inners {
					in := binaryExpr{op: inner, l: b, r: c}
					innerText := "b " + inner + " c"
					if innerLevel <= outerLevel {
						innerText = "(" + innerText + ")"
					}
					left := text(binaryExpr{op: outer, l: in, r: a})
					if want := innerText + " " + outer + " a"; left != want {
						t.Errorf("(b %s c) %s a: got %q, want %q", inner, outer, left, want)
					}
					right := text(binaryExpr{op: outer, l: a, r: in})
					if want := "a " + outer + " " + innerText; right != want {
						t.Errorf("a %s (b %s c): got %q, want %q", outer, inner, right, want)
					}
				}
			}
		}
	}
}

func TestExpressionParentheses(t *testing.T) {
	a, b, c := NewVar("a"), NewVar("b"), NewVar("c")
	tests := []struct {
		rule string
		x    Expr
		want string
	}{
		// not binds tighter than every binary operator, including comparison.
		{"not before comparison", Eq(Not(a), b), "not a == b"},
		{"comparison under not", Not(Eq(a, b)), "not (a == b)"},
		{"addition under not", Not(Add(a, b)), "not (a + b)"},
		{"not under and", And(Not(a), b), "not a and b"},
		{"not under not", Not(Not(a)), "not not a"},

		// Unary minus binds tighter than multiplication and looser than not.
		{"minus before multiplication", Mul(Neg(a), b), "-a * b"},
		{"multiplication under minus", Neg(Mul(a, b)), "-(a * b)"},
		{"minus under not", Not(Neg(a)), "not (-a)"},
		{"not under minus", Neg(Not(a)), "-not a"},
		{"minus under minus", Neg(Neg(a)), "-(-a)"},
		{"negative number under minus", Neg(-2), "-(-2)"},
		{"negative number under multiplication", Mul(-2, a), "-2 * a"},
		{"negative number under not", Not(-2), "not (-2)"},

		// Operators of the same precedence always get parentheses.
		{"left-nested subtraction", Sub(Sub(a, b), c), "(a - b) - c"},
		{"right-nested subtraction", Sub(a, Sub(b, c)), "a - (b - c)"},
		{"chained addition", Add(a, b, c), "(a + b) + c"},
		{"chained and", And(a, b, c), "(a and b) and c"},
		{"chained comparison", Lt(Lt(a, b), c), "(a < b) < c"},

		// Looser operators under tighter ones.
		{"and under comparison-free or", Or(And(a, b), c), "a and b or c"},
		{"or under and", And(Or(a, b), c), "(a or b) and c"},
		{"membership under and", And(In(a, b), Lt(b, c)), "a in b and b < c"},
		{"addition under multiplication", Mul(Add(a, b), c), "(a + b) * c"},

		// Field and index access bind tighter than everything but parentheses.
		{"field of a sum", Field(Add(a, b), "x"), "(a + b).x"},
		{"index of not", Index(Not(a), 0), "(not a)[0]"},
		{"minus before field", Neg(a.Field("x")), "-a.x"},
		{"not before index", Not(a.Index(0)), "not a[0]"},
		{"field of a negative number", Field(-1, "x"), "(-1).x"},
		{"chained access", a.Field("runs").Index(0).Field("name"), "a.runs[0].name"},
		{"field that is not an identifier", a.Field("my-key"), `a["my-key"]`},

		// Function arguments and list items are separated by commas and need no parentheses.
		{"sum as an argument", Func("f", Add(a, b), Or(b, c)), "f(a + b, b or c)"},
		{"sum in a list", toExpr(List{Add(a, 1)}), "[a + 1]"},

		// RawExpr is unknown text, so it is parenthesized as an operand.
		{"raw text alone", RawExpr("x or y"), "x or y"},
		{"raw text under and", And(RawExpr("x or y"), c), "(x or y) and c"},
		{"raw text under not", Not(RawExpr("x")), "not (x)"},
		{"raw text under field", Field(RawExpr("m"), "k"), "(m).k"},
	}
	for _, tc := range tests {
		t.Run(tc.rule, func(t *testing.T) {
			if got := text(tc.x); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestOfficialOrderMatchesTable keeps the restated order and the writer's table in step.
func TestOfficialOrderMatchesTable(t *testing.T) {
	seen := map[string]bool{}
	for level, ops := range officialOrder {
		for _, op := range ops {
			seen[op] = true
			if got, want := binaryPrec[op], precOr+level; got != want {
				t.Errorf("binaryPrec[%q] = %d, want %d", op, got, want)
			}
		}
	}
	for op := range binaryPrec {
		if !seen[op] {
			t.Errorf("operator %q is not in the reference table", op)
		}
	}
	if precMul >= precNeg || precNeg >= precNot || precNot >= precAccess {
		t.Errorf("unary order must be * < unary minus < not < access, got %d %d %d %d", precMul, precNeg, precNot, precAccess)
	}
}
