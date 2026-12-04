package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestParsePsReadsOneObjectPerLine(t *testing.T) {
	out := []byte(`{"Service":"prometheus","Labels":"com.docker.compose.project=demo,com.taradix.taramatic.config-hash=abc"}
{"Service":"nginx","Labels":"com.docker.compose.project=demo"}
`)
	got, err := parsePs(out)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"prometheus": "abc", "nginx": ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParsePsReadsAnArray(t *testing.T) {
	out := []byte(`[{"Service":"prometheus","Labels":"com.taradix.taramatic.config-hash=abc"}]`)
	got, err := parsePs(out)
	if err != nil {
		t.Fatal(err)
	}
	if got["prometheus"] != "abc" {
		t.Errorf("got %v", got)
	}
}

func TestParsePsWithNoContainers(t *testing.T) {
	got, err := parsePs([]byte(""))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestPlan(t *testing.T) {
	wanted := map[string]string{
		"same":    "h1",
		"changed": "new",
		"new":     "h2",
		"legacy":  "h3",
	}
	running := map[string]string{
		"same":    "h1",
		"changed": "old",
		"legacy":  "",
		"dropped": "h4",
	}
	got := plan(wanted, running)
	want := []change{
		{"changed", "files changed"},
		{"dropped", "no longer mounts tracked files"},
		{"legacy", "no fingerprint yet"},
		{"new", "not running"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestWriteOverride(t *testing.T) {
	path, err := writeOverride(map[string]string{"prometheus": "abc"})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Services map[string]struct {
			Labels map[string]string
		}
	}
	if err := json.Unmarshal(content, &got); err != nil {
		t.Fatal(err)
	}
	if got.Services["prometheus"].Labels[hashLabel] != "abc" {
		t.Errorf("got %s", content)
	}
}
