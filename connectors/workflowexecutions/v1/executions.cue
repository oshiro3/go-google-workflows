// Methods of projects.locations.workflows.executions.
package workflowexecutions

// run is a Workflows-only method that is not in the Discovery document. It is
// written from the connector reference (checked 2026-12-26):
// https://cloud.google.com/workflows/docs/reference/googleapis/workflowexecutions/v1/projects.locations.workflows.executions/run
// With skip_polling in connector_params, it returns nothing.
methods: ProjectsLocationsWorkflowsExecutionsRun: {
	call: "googleapis.workflowexecutions.v1.projects.locations.workflows.executions.run"
	args: {
		workflow_id!: string
		// Defaults to the location of the current project.
		location?: string
		// Defaults to the current project.
		project_id?: string
		// Execution parameters of any type.
		argument?: _
	}
	// The workflow execution's result, whatever the workflow returns.
	response: _
}

methods: ProjectsLocationsWorkflowsExecutionsCreate: {
	call: "googleapis.workflowexecutions.v1.projects.locations.workflows.executions.create"
	args: {
		// Format is projects/{project}/locations/{location}/workflows/{workflow}.
		parent!: string
	}
	body:     #ExecutionInput
	response: #Execution
}

// The Discovery document uses Execution for both the request and the response.
// ExecutionInput is Execution without the readOnly fields.
#ExecutionInput: {
	// A JSON string, not a map.
	argument?:                                 string
	callLogLevel?:                             #CallLogLevel
	disableConcurrencyQuotaOverflowBuffering?: bool
	executionHistoryLevel?:                    #ExecutionHistoryLevel
	labels?: [string]: string
}

#Execution: {
	name?:     string
	state?:    "STATE_UNSPECIFIED" | "ACTIVE" | "SUCCEEDED" | "FAILED" | "CANCELLED" | "UNAVAILABLE" | "QUEUED"
	argument?: string
	// A JSON string.
	result?:                                   string
	error?:                                    #Error
	stateError?:                               #StateError
	status?:                                   #Status
	createTime?:                               string
	startTime?:                                string
	endTime?:                                  string
	duration?:                                 string
	workflowRevisionId?:                       string
	callLogLevel?:                             #CallLogLevel
	disableConcurrencyQuotaOverflowBuffering?: bool
	executionHistoryLevel?:                    #ExecutionHistoryLevel
	labels?: [string]: string
}

#CallLogLevel: "CALL_LOG_LEVEL_UNSPECIFIED" | "LOG_ALL_CALLS" | "LOG_ERRORS_ONLY" | "LOG_NONE"

#ExecutionHistoryLevel: "EXECUTION_HISTORY_LEVEL_UNSPECIFIED" | "EXECUTION_HISTORY_BASIC" | "EXECUTION_HISTORY_DETAILED"

#Error: {
	payload?:    string
	context?:    string
	stackTrace?: #StackTrace
}

#StackTrace: {
	elements?: [...#StackTraceElement]
}

#StackTraceElement: {
	step?:     string
	routine?:  string
	position?: #Position
}

// The numbers are int64, which are strings in JSON.
#Position: {
	line?:   string
	column?: string
	length?: string
}

#StateError: {
	type?:    "TYPE_UNSPECIFIED" | "KMS_ERROR"
	details?: string
}

#Status: {
	currentSteps?: [...#Step]
}

#Step: {
	routine?: string
	step?:    string
}
