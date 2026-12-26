// Package pubsub provides the Cloud Workflows connector for Pub/Sub v1.
//
// The structs in this package are generated from the CUE files in this
// directory by tools/connectorgen. Write the CUE files after checking the
// latest Discovery document on the web:
// https://pubsub.googleapis.com/$discovery/rest?version=v1
//
// Each <resource>.cue holds the methods of one resource, such as topics.cue for
// projects.topics.*, and the types only they use. types.cue holds the types
// that methods of several resources use.
package pubsub

//go:generate go run -C ../../../tools/connectorgen . ../../connectors/pubsub/v1
