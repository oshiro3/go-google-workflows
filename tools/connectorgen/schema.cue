// Schema applied to each value of methods in a service's CUE file.
// See doc/design/connector/design.md for the details of each field.
#Method: {
	call!:     string
	args?:     {...}
	body?:     _
	response?: _
	waits:     bool | *false
}
