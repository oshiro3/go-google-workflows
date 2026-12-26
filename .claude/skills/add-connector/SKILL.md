---
name: add-connector
description: Add a Cloud Workflows connector method (or a new service or version) to connectors/ by writing its CUE definition from the latest Discovery document and generating the Go code. Use when asked to add, define or update a connector method such as pubsub topics.publish.
---

# Add a connector method

Connector methods are defined in CUE by hand and the Go code is generated from it by `tools/connectorgen`. The rules are in `doc/design/connector/design.md`; read it if anything below is unclear.

## Rules

- Define only the methods the user asked for. Never define a whole service.
- The latest Discovery document on the web is the reference. Do not save it in the repository.
- Layout: `connectors/<service>/<version>/`, package name = service name (Discovery's `name`), directory = Discovery's `version` (`v1`, `v1beta1`, ...).
- A method goes in the file named after its resource: `projects.topics.publish` goes in `topics.cue`, `projects.locations.workflows.executions.run` in `executions.cue`.
- Types used only by that resource's methods go in the same file. Types used by methods of several resources go in `types.cue`; move a type there when a second resource starts using it.
- Types are never shared across versions.
- Comments in CUE and Go are English.

## Steps

1. **Read the Discovery document**: `https://<service>.googleapis.com/$discovery/rest?version=<version>`. Download it with curl into the scratchpad and inspect it with `python3 -I`. For the method, collect:
   - `id` (becomes `call`: `googleapis.` + id with the version inserted, e.g. `googleapis.pubsub.v1.projects.topics.publish`)
   - `parameters` (path and query arguments; `required: true` → `!`)
   - `request.$ref` and `response.$ref`, and every schema they reach through `$ref` and `items`
   - Methods not in Discovery (such as Workflow Executions `executions.run`) are written from the Workflows connector reference instead.

2. **Write the CUE** in `<resource>.cue`:

   ```cue
   // Methods of projects.topics.
   package pubsub

   methods: ProjectsTopicsPublish: {
   	call: "googleapis.pubsub.v1.projects.topics.publish"
   	args: topic!: string
   	body:     #PublishRequest
   	response: #PublishResponse
   }

   #PublishRequest: {
   	messages!: [...#PubsubMessage]
   }
   ```

   - Method key: the Go struct name, the id's resource path and method in CamelCase (`ProjectsTopicsPublish`).
   - `args`: path and query parameters only. `body` and `connector_params` are reserved.
   - Required `!`, optional `?`. Enum → `"A" | "B"`. `additionalProperties` → `[string]: T`. Array → `[...T]`. `integer` → `int`, `number` → `number`, `string` (including int64 and byte formats) → `string`, `any` → `_`.
   - Leave out fields that the server fills in: `readOnly` in Discovery, or described as not to be set by the caller.
   - `waits: true` when the method's page in the connector reference (`https://docs.cloud.google.com/workflows/docs/reference/googleapis/<service>/<version>/<resource>/<method>`) says "This method waits". Do not infer it from the response type: `executions.create` waits but returns an `Execution`.
   - Name definitions after the Discovery schema (`#PubsubMessage`). When one schema is both a request and a response, define the response under its own name with the readOnly fields, and the request as `<Name>Input` without them (`#Execution` and `#ExecutionInput`).
   - A field whose description starts with "Required." is required even when Discovery does not mark it.

3. **For a new service or version**, create `doc.go` like the existing ones:

   ```go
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
   ```

4. **Generate and test** from the repository root:

   ```sh
   go generate ./connectors/...
   (cd tools/connectorgen && go test ./...)
   go vet ./... && go test ./...
   ```

   The generator rejects a `call` that does not match the directory's service and version, a method in the wrong resource file, and a definition that does not match `#Method`.

5. **Add a test** in `connector_test.go` for a method that is new or has unusual types: the emitted YAML and at least one argument violation.

6. **Report** to the user which methods and types were added, the Discovery URL and the date it was checked, and any fields left out (readOnly) or judgment calls (`waits`, types written as `_`).
