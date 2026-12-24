package main

import (
	"reflect"
	"testing"
)

func TestDeployStepsPullThenUp(t *testing.T) {
	got := deploySteps([]string{"compose.yml"}, "override.json", []string{"--detach"})
	want := [][]string{
		{"compose", "-f", "compose.yml", "pull", "--quiet"},
		{"compose", "-f", "compose.yml", "-f", "override.json", "up", "--detach"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
