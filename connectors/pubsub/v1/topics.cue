// Methods of projects.topics.
// Fields that the server fills in (readOnly or "must not be populated by the
// publisher") are left out of request types.
package pubsub

methods: ProjectsTopicsPublish: {
	call: "googleapis.pubsub.v1.projects.topics.publish"
	args: {
		// Format is projects/{project}/topics/{topic}.
		topic!: string
	}
	body:     #PublishRequest
	response: #PublishResponse
}

#PublishRequest: {
	messages!: [...#PubsubMessage]
}

#PublishResponse: {
	messageIds?: [...string]
}
