package main

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestGeneratedFilesAreUpToDate fails when a connector's CUE file was edited
// without running go generate ./connectors/... in the main module.
func TestGeneratedFilesAreUpToDate(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join("..", "..", "connectors", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Fatal("no connector directories")
	}
	for _, dir := range dirs {
		want, err := generateDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		have, err := filepath.Glob(filepath.Join(dir, "*_gen.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range have {
			if _, ok := want[name]; !ok {
				t.Errorf("%s is not produced by any CUE file; run go generate ./connectors/...", name)
			}
		}
		for name, src := range want {
			got, err := os.ReadFile(name)
			if err != nil || !bytes.Equal(got, src) {
				t.Errorf("%s is out of date; run go generate ./connectors/...", name)
			}
		}
	}
}

const sampleTypes = `package sample

#Thing: {
	id!:    string
	state?: "ACTIVE" | "DELETED"
	score?: number
	tags?: [...string]
	labels?: [string]: string
	parent?: #Thing
	extra?:  _
	level?:  #Level
}

#Level: "LOW" | "HIGH"

#Unused: {a?: string}
`

const sampleThings = `package sample

methods: {
	ProjectsThingsGet: {
		call: "googleapis.sample.v1.projects.things.get"
		args: {
			name!:      string
			page_size?: int
		}
		response: #Thing
	}
	ProjectsThingsCreate: {
		call:  "googleapis.sample.v1.projects.things.create"
		args: parent!: string
		body:  #CreateRequest
		waits: true
	}
}

#CreateRequest: {thing!: #Thing}
`

func TestGenerate(t *testing.T) {
	out, err := generate("sample", "v1", map[string][]byte{
		"types.cue":  []byte(sampleTypes),
		"things.cue": []byte(sampleThings),
		"empty.cue":  []byte("package sample\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(out)); !slices.Equal(got, []string{"things_gen.go", "types_gen.go"}) {
		t.Fatalf("files = %v", got)
	}
	things, types := string(out["things_gen.go"]), string(out["types_gen.go"])
	for _, want := range []string{
		"from things.cue.",
		"package sample",
		"type ProjectsThingsGet struct {",
		"Name            any // name, required",
		"PageSize        any // page_size",
		"if c.PageSize != nil {\n\t\targs[\"page_size\"] = c.PageSize",
		"Body            any // body, required",
		"ResultType: typeThing,",
		"Waits:  true,",
		"// The call waits for the long-running operation to finish.",
		`typeCreateRequest = new(wf.Type)`,
		`{Name: "thing", Required: true, Type: typeThing}`, // a definition in another file
		`{Name: "connector_params", Type: wf.ConnectorParamsType}`,
	} {
		if !strings.Contains(things, want) {
			t.Errorf("things_gen.go does not contain %q:\n%s", want, things)
		}
	}
	for _, want := range []string{
		"from types.cue.",
		`{Name: "id", Required: true, Type: &wf.Type{Kind: wf.KindString}}`,
		`{Name: "state", Type: &wf.Type{Kind: wf.KindString, Enum: []string{"ACTIVE", "DELETED"}}}`,
		`{Name: "score", Type: &wf.Type{Kind: wf.KindDouble}}`,
		`{Name: "tags", Type: &wf.Type{Kind: wf.KindList, Elem: &wf.Type{Kind: wf.KindString}}}`,
		`{Name: "labels", Type: &wf.Type{Kind: wf.KindMap, Elem: &wf.Type{Kind: wf.KindString}}}`,
		`{Name: "parent", Type: typeThing}`, // a definition that refers to itself
		`{Name: "extra", Type: &wf.Type{Kind: wf.KindAny}}`,
		`{Name: "level", Type: typeLevel}`,
		`*typeLevel = wf.Type{Kind: wf.KindString, Enum: []string{"LOW", "HIGH"}}`,
	} {
		if !strings.Contains(types, want) {
			t.Errorf("types_gen.go does not contain %q:\n%s", want, types)
		}
	}
	if strings.Contains(types, "typeUnused") || strings.Contains(types, "type ProjectsThings") {
		t.Errorf("types_gen.go holds what it should not:\n%s", types)
	}
}

func TestGenerateRejects(t *testing.T) {
	tests := map[string]struct{ version, file, src string }{
		"missing call":               {"v1", "a.cue", `methods: A: {args: a?: string}`},
		"call not googleapis":        {"v1", "a.cue", `methods: A: {call: "http.get"}`},
		"unknown method field":       {"v1", "a.cue", `methods: A: {call: "googleapis.x.v1.a.get", extra: 1}`},
		"reserved argument":          {"v1", "a.cue", `methods: A: {call: "googleapis.x.v1.a.get", args: body?: string}`},
		"disjunction of non-strings": {"v1", "a.cue", `methods: A: {call: "googleapis.x.v1.a.get", args: a?: 1 | 2}`},
		"other service":              {"v1", "a.cue", `methods: A: {call: "googleapis.y.v1.a.get"}`},
		"other version":              {"v1", "a.cue", `methods: A: {call: "googleapis.x.v2.a.get"}`},
		"directory not a version":    {"latest", "a.cue", `methods: A: {call: "googleapis.x.latest.a.get"}`},
		"file of another resource":   {"v1", "b.cue", `methods: A: {call: "googleapis.x.v1.a.get"}`},
		"no resource":                {"v1", "a.cue", `methods: A: {call: "googleapis.x.v1.get"}`},
		"package of another name":    {"v1", "a.cue", "package y\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			src := tt.src
			if !strings.HasPrefix(src, "package ") {
				src = "package x\n" + src
			}
			if _, err := generate("x", tt.version, map[string][]byte{tt.file: []byte(src)}); err == nil {
				t.Error("generate succeeded")
			}
		})
	}
}

func TestGoField(t *testing.T) {
	for in, want := range map[string]string{
		"max_delay": "MaxDelay", "topic": "Topic", "pageToken": "PageToken",
		"workflow_id": "WorkflowID", "workflowId": "WorkflowID", "message_ids": "MessageIDs", "id": "ID",
		"idle_time": "IdleTime", "valid": "Valid",
	} {
		if got := goField(in); got != want {
			t.Errorf("goField(%q) = %q, want %q", in, got, want)
		}
	}
}
