// Types that methods of several resources use.
package storagetransfer

#Operation: {
	name?:  string
	done?:  bool
	error?: #Status
	metadata?: [string]: _
	response?: [string]: _
}

#Status: {
	code?:    int
	message?: string
	details?: [...{[string]: _}]
}
