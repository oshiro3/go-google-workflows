// Methods of projects.locations.workflows.executions.
package workflowexecutions

// run is a Workflows-only method that is not in the Discovery document. It is
// written from the connector reference (checked 2026-12-26):
// https://cloud.google.com/workflows/docs/reference/googleapis/workflowexecutions/v1/projects.locations.workflows.executions/run
// It starts an execution and waits for it to finish. With skip_polling it
// returns nothing.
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
	waits:    true
}
