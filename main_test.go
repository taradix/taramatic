package main

import (
	"reflect"
	"testing"
)

func TestDeployStepsPullUpPruneThenList(t *testing.T) {
	got := deploySteps([]string{"compose.yml"}, "override.json", []string{"--detach"})
	want := [][]string{
		{"compose", "-f", "compose.yml", "pull", "--quiet"},
		{"compose", "-f", "compose.yml", "-f", "override.json", "up", "--detach"},
		{"image", "prune", "--all", "--force", "--filter", "until=168h"},
		{"compose", "-f", "compose.yml", "ps"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
