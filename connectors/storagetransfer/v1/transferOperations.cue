// Methods of transferOperations.
package storagetransfer

methods: TransferOperationsGet: {
	call: "googleapis.storagetransfer.v1.transferOperations.get"
	args: {
		// Format is transferOperations/{operation}.
		name!: string
	}
	response: #Operation
}
