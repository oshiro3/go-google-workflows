package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestGeneratedFilesAreUpToDate fails when std/stdlib.json was edited
// without running go generate in std.
func TestGeneratedFilesAreUpToDate(t *testing.T) {
	dir := filepath.Join("..", "..", "std")
	src, err := os.ReadFile(filepath.Join(dir, "stdlib.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tb table
	if err := json.Unmarshal(src, &tb); err != nil {
		t.Fatal(err)
	}
	files, err := generate(tb)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("std/%s is out of date; run go generate in std", name)
		}
	}
}

func TestNames(t *testing.T) {
	tests := map[string]string{
		goName("http.get"):                    "HTTPGet",
		goName("experimental.executions.run"): "ExecutionsRun",
		goName("text.find_all_regex"):         "TextFindAllRegex",
		camel("private_service_name"):         "PrivateServiceName",
		camel("ca_certificate"):               "CACertificate",
		lowerIdent("map"):                     "m",
		lowerIdent("http_callback_method"):    "httpCallbackMethod",
		lowerIdent("workflow_id"):             "workflowID",
		refURL("experimental.executions.run"): "https://docs.cloud.google.com/workflows/docs/reference/stdlib/experimental.executions/run",
		refURL("text.split"):                  "https://docs.cloud.google.com/workflows/docs/reference/stdlib/text/split",
	}
	for got, want := range tests {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
