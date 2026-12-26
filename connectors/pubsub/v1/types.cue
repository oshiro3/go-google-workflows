// Types that methods of several resources use.
package pubsub

// Also used by projects.subscriptions.pull, through ReceivedMessage.
#PubsubMessage: {
	// Base64-encoded bytes.
	data?: string
	attributes?: [string]: string
	orderingKey?: string
}
