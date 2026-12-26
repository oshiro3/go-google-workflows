// Methods of transferJobs.
package storagetransfer

methods: TransferJobsRun: {
	call: "googleapis.storagetransfer.v1.transferJobs.run"
	args: {
		// Format is transferJobs/{job}.
		jobName!: string
	}
	body:     #RunTransferJobRequest
	response: #Operation
	waits:    true
}

#RunTransferJobRequest: {
	// Described as required in the Discovery document.
	projectId!: string
}
