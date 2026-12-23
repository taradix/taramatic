package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestSplitImage(t *testing.T) {
	tests := []struct {
		ref, repo, tag, digest string
	}{
		{"nginx:1.31-alpine", "nginx", "1.31-alpine", ""},
		{"redis", "redis", "latest", ""},
		{"docker.io/library/postgres:19", "postgres", "19", ""},
		{"ghcr.io/taradix/taramid-api:abc", "ghcr.io/taradix/taramid-api", "abc", ""},
		{"registry:5000/app", "registry:5000/app", "latest", ""},
		{"ghcr.io/taradix/x:latest@sha256:1", "ghcr.io/taradix/x", "latest", "sha256:1"},
		{"alpine@sha256:2", "alpine", "", "sha256:2"},
	}
	for _, tt := range tests {
		repo, tag, digest := splitImage(tt.ref)
		if repo != tt.repo || tag != tt.tag || digest != tt.digest {
			t.Errorf("splitImage(%q) = %q, %q, %q", tt.ref, repo, tag, digest)
		}
	}
}

const old, recent = "2026-12-01 10:00:00 +0000 UTC", "2026-12-20 10:00:00 +0000 UTC"

func TestStaleImagesKeepsCurrentAndRecentImages(t *testing.T) {
	current := []string{"nginx:1.31", "ghcr.io/taradix/x:latest@sha256:new"}
	listed := []listedImage{
		{Repository: "nginx", Tag: "1.31", Digest: "<none>", ID: "a", CreatedAt: old},
		{Repository: "nginx", Tag: "1.30", Digest: "<none>", ID: "b", CreatedAt: old},
		{Repository: "nginx", Tag: "1.32", Digest: "<none>", ID: "c", CreatedAt: recent},
		{Repository: "ghcr.io/taradix/x", Tag: "<none>", Digest: "sha256:old", ID: "d", CreatedAt: old},
		{Repository: "ghcr.io/taradix/x", Tag: "<none>", Digest: "sha256:new", ID: "e", CreatedAt: old},
		{Repository: "ghcr.io/taradix/x", Tag: "latest", Digest: "sha256:older", ID: "g", CreatedAt: old},
		{Repository: "<none>", Tag: "<none>", Digest: "<none>", ID: "f", CreatedAt: old},
	}
	cutoff := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)

	got, err := staleImages(current, listed, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"nginx:1.30", "ghcr.io/taradix/x@sha256:old", "ghcr.io/taradix/x:latest", "f"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestStaleImagesRejectsUnknownDates(t *testing.T) {
	listed := []listedImage{{Repository: "nginx", Tag: "1.30", ID: "a", CreatedAt: "yesterday"}}
	if _, err := staleImages([]string{"nginx:1.31"}, listed, time.Now()); err == nil {
		t.Error("want an error")
	}
}

// fakeDocker puts a docker on PATH that prints listing for image ls and logs
// its other arguments to the returned file, failing image rm.
func fakeDocker(t *testing.T, listing string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	script := "#!/bin/sh\n" +
		"if [ \"$1 $2\" = 'image ls' ]; then echo \"$*\" >> " + log + "; cat <<'EOF'\n" + listing + "EOF\nexit 0; fi\n" +
		"echo \"$*\" >> " + log + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestPruneImagesRemovesStaleImagesOfTheProjectRepositories(t *testing.T) {
	log := fakeDocker(t, `{"Repository":"nginx","Tag":"1.30","Digest":"<none>","ID":"b","CreatedAt":"`+old+`"}
{"Repository":"nginx","Tag":"1.31","Digest":"<none>","ID":"a","CreatedAt":"`+old+`"}
`)
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)

	if err := pruneImages(context.Background(), t.TempDir(), []string{"nginx:1.31"}, now); err != nil {
		t.Fatal(err)
	}

	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	want := "image ls --digests --no-trunc --format {{json .}} --filter reference=nginx\nimage rm nginx:1.30\n"
	if string(calls) != want {
		t.Errorf("got calls %q, want %q", calls, want)
	}
}
