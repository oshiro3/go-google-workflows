// Types that methods of several resources use.
package bigquerydatatransfer

// Used only in responses, so it includes the readOnly fields.
#TransferRun: {
	name?:                    string
	state?:                   "TRANSFER_STATE_UNSPECIFIED" | "PENDING" | "RUNNING" | "SUCCEEDED" | "FAILED" | "CANCELLED"
	errorStatus?:             #Status
	scheduleTime?:            string
	runTime?:                 string
	startTime?:               string
	endTime?:                 string
	updateTime?:              string
	schedule?:                string
	dataSourceId?:            string
	destinationDatasetId?:    string
	notificationPubsubTopic?: string
	emailPreferences?:        #EmailPreferences
	parameterConfig?:         #ParameterConfig
	params?: [string]: _
	// An int64, which is a string in JSON.
	userId?: string
}

#EmailPreferences: {
	enableFailureEmail?: bool
}

#ParameterConfig: {
	secretManagerManagedParams?: [...string]
}

#Status: {
	code?:    int
	message?: string
	details?: [...{[string]: _}]
}
