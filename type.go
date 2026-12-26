package workflows

// Type describes the structure of a connector argument, body or result.
// The connector packages build Types from their CUE definitions.
//
//   - A scalar has Kind KindBool, KindInt, KindDouble or KindString.
//     A string with Enum accepts only those values.
//   - A list has Kind KindList and the element type in Elem.
//   - An object has Kind KindMap and its fields in Fields.
//   - A map with free keys has Kind KindMap, no Fields, and the value type in Elem.
//   - KindAny accepts any value.
type Type struct {
	Kind   Kind
	Elem   *Type
	Fields []TypeField
	Enum   []string
}

// TypeField is a field of an object Type.
type TypeField struct {
	Name     string
	Required bool
	Type     *Type
}

// field returns the field with the given name, or nil.
func (t *Type) field(name string) *TypeField {
	for i := range t.Fields {
		if t.Fields[i].Name == name {
			return &t.Fields[i]
		}
	}
	return nil
}

func (t *Type) isObject() bool { return t != nil && t.Kind == KindMap && t.Fields != nil }

// ConnectorParamsType is the type of connector_params, which every connector
// call accepts. See
// https://cloud.google.com/workflows/docs/reference/googleapis#connector_parameters
var ConnectorParamsType = &Type{Kind: KindMap, Fields: []TypeField{
	{Name: "timeout", Type: &Type{Kind: KindDouble}},
	{Name: "polling_policy", Type: &Type{Kind: KindMap, Fields: []TypeField{
		{Name: "initial_delay", Type: &Type{Kind: KindDouble}},
		{Name: "multiplier", Type: &Type{Kind: KindDouble}},
		{Name: "max_delay", Type: &Type{Kind: KindDouble}},
	}}},
	{Name: "skip_polling", Type: &Type{Kind: KindBool}},
	{Name: "scopes", Type: &Type{Kind: KindAny}}, // a string or a list of strings
}}
