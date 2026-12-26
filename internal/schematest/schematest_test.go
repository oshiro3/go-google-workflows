package schematest

import "testing"

// TestValidate makes sure that the schema is applied: a check that accepts
// everything would go unnoticed in the other tests.
func TestValidate(t *testing.T) {
	tests := []struct {
		name, yaml string
		valid      bool
	}{
		{"valid", "main:\n  steps:\n    - a:\n        return: 1\n", true},
		{"list of steps without main", "- a:\n    return: 1\n", false},
		{"unknown step key", "main:\n  steps:\n    - a:\n        retrun: 1\n", false},
		{"steps is not a list", "main:\n  steps:\n    a:\n      return: 1\n", false},
		{"for without in or range", "main:\n  steps:\n    - a:\n        for:\n          value: v\n          steps:\n            - b:\n                next: continue\n", false},
		{"number as an expression", "main:\n  steps:\n    - a:\n        raise:\n          code: ${c}\n", true},
		{"number as a string", "main:\n  steps:\n    - a:\n        raise:\n          code: many\n", false},
		{"range as one expression", "main:\n  steps:\n    - a:\n        for:\n          value: v\n          range: ${[x, y]}\n          steps:\n            - b:\n                next: continue\n", true},
		{"range as a list of expressions", "main:\n  steps:\n    - a:\n        for:\n          value: v\n          range: [\"${x}\", \"${y}\"]\n          steps:\n            - b:\n                next: continue\n", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := Validate([]byte(tc.yaml)); (err == nil) != tc.valid {
				t.Errorf("valid = %v, want %v (%v)", err == nil, tc.valid, err)
			}
		})
	}
}
