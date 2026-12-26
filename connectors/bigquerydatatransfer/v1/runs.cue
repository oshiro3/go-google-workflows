// Methods of projects.locations.transferConfigs.runs.
package bigquerydatatransfer

methods: ProjectsLocationsTransferConfigsRunsGet: {
	call: "googleapis.bigquerydatatransfer.v1.projects.locations.transferConfigs.runs.get"
	args: {
		// Format is projects/{project}/locations/{location}/transferConfigs/{config}/runs/{run}
		// or projects/{project}/transferConfigs/{config}/runs/{run}.
		name!: string
	}
	response: #TransferRun
}
