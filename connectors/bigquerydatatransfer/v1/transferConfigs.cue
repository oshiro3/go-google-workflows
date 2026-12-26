// Methods of projects.locations.transferConfigs.
package bigquerydatatransfer

methods: ProjectsLocationsTransferConfigsStartManualRuns: {
	call: "googleapis.bigquerydatatransfer.v1.projects.locations.transferConfigs.startManualRuns"
	args: {
		// Format is projects/{project}/locations/{location}/transferConfigs/{config}
		// or projects/{project}/transferConfigs/{config}.
		parent!: string
	}
	body:     #StartManualTransferRunsRequest
	response: #StartManualTransferRunsResponse
	waits:    true
}

#StartManualTransferRunsRequest: {
	// Timestamps are RFC 3339 strings.
	requestedRunTime?:   string
	requestedTimeRange?: #TimeRange
}

#TimeRange: {
	startTime?: string
	endTime?:   string
}

#StartManualTransferRunsResponse: {
	runs?: [...#TransferRun]
}
